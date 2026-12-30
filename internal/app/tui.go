package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/alexandre-daubois/ember/internal/exporter"
	"github.com/alexandre-daubois/ember/internal/fetcher"
	"github.com/alexandre-daubois/ember/internal/model"
	"github.com/alexandre-daubois/ember/internal/ui"
	"github.com/alexandre-daubois/ember/pkg/plugin"
	"github.com/charmbracelet/colorprofile"
)

func runTUI(f fetcher.Fetcher, cfg *config, interval time.Duration, hasFrankenPHP bool, version string, plugins []plugin.Plugin, logSetup func(*ui.Config) func()) error {
	uiCfg := ui.Config{
		Interval:      interval,
		SlowThreshold: time.Duration(cfg.slowThreshold) * time.Millisecond,
		Version:       version,
		HasFrankenPHP: hasFrankenPHP,
		Plugins:       plugins,
	}

	// Bubble Tea intercepts SIGINT, but not SIGTERM. Without this trap a
	// `systemctl stop` or `kill <pid>` would skip our defer chain (and leave
	// a stale "__ember__" sink in Caddy). The relay is installed *before*
	// setupLogSource so a signal received during admin-API registration
	// (which may block up to 3s) still drains through the defer chain
	// instead of Go's default terminate-on-signal handler.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM)
	defer close(sigCh)
	defer signal.Stop(sigCh)

	logCleanup := logSetup(&uiCfg)
	defer logCleanup()

	var srv *http.Server
	if cfg.expose != "" {
		holder := &exporter.StateHolder{}
		uiCfg.OnStateUpdate = func(s model.State, pluginExports []plugin.PluginExport) {
			holder.StoreAll(s.CopyForExport(), pluginExports)
		}

		// StoreAll keys the single TUI slot under "". Mapping that key to the
		// effective polling interval keeps /healthz from flapping to "stale"
		// between polls when an ,interval= suffix (or TOML endpoint key)
		// exceeds the threshold derived from the global --interval.
		srv = newMetricsServer(cfg.expose, newMetricsHandler(holder, cfg, map[string]time.Duration{"": interval}, nil))

		listenErr := startMetricsServer(srv)

		select {
		case err, ok := <-listenErr:
			if ok {
				return err
			}
		case <-time.After(50 * time.Millisecond):
		}

		uiCfg.MetricsServerErr = listenErr
	}

	app := ui.NewApp(f, uiCfg)
	defer app.Close()
	var opts []tea.ProgramOption
	if cfg.noColor {
		// colorprofile ignores --no-color, and NO_COLOR values that do not parse as a true bool.
		opts = append(opts, tea.WithColorProfile(colorprofile.ASCII))
	}
	p := tea.NewProgram(app, opts...)

	// Goroutine started after p is initialized. A SIGTERM received during
	// setup is buffered in sigCh (capacity 1) and picked up here.
	go func() {
		if _, ok := <-sigCh; ok {
			p.Quit()
		}
	}()

	if _, err := p.Run(); err != nil {
		return err
	}

	if srv != nil {
		stopMetricsServer(srv)
	}

	return nil
}

// startMetricsServer runs the exposed metrics server and reports a listen
// failure on the returned channel. It closes the channel when the server stops
// for any other reason, so the TUI command parked on it can return.
func startMetricsServer(srv *http.Server) <-chan error {
	errCh := make(chan error, 1)
	go func() {
		defer close(errCh)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("metrics server on %s: %w", srv.Addr, err)
		}
	}()
	return errCh
}

// setupLogSource starts streaming Caddy access logs into the UI buffer.
// Strategy:
//  1. --stdin-logs: read the logs already being piped in and touch Caddy not
//     at all, which is the only option when the admin API is read-only.
//  2. --log-listen <addr>: bind on the given address (e.g. ":9210" for remote
//     Caddy).
//  3. Auto: when Caddy looks reachable from the same host, bind a free
//     loopback port and ask Caddy to push logs to it.
//
// In the two listener modes Ember hot-registers an "__ember__" sink in Caddy
// and enables access logging on every server that did not already have a logs
// block. The returned cleanup function reverses both changes.
func setupLogSource(cfg *config, f fetcher.Fetcher, uiCfg *ui.Config) func() {
	if cfg.stdinLogs {
		startStdinListener(uiCfg)
		return func() {}
	}
	addr, ok := logListenAddr(cfg)
	if !ok {
		return func() {}
	}
	if cleanup, ok := startNetListener(addr, f, uiCfg); ok {
		return cleanup
	}
	return func() {}
}

func logListenAddr(cfg *config) (string, bool) {
	if cfg.logListen != "" {
		return cfg.logListen, true
	}
	return "127.0.0.1:0", isLocalAdminAddr(cfg.addrs[0].url)
}

// startStdinListener feeds the UI buffers from standard input. There is no
// cleanup counterpart to the net listener's: nothing was registered in Caddy,
// and a blocking Scan cannot be interrupted, so the reader simply lives until
// the process exits.
func startStdinListener(uiCfg *ui.Config) {
	accessBuf, runtimeBuf, routeAgg, store := newLogBuffers()
	uiCfg.LogBuffer, uiCfg.RuntimeLogBuffer, uiCfg.RouteAggregator = accessBuf, runtimeBuf, routeAgg
	uiCfg.LogSource = "stdin"

	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 0, 64*1024), stdinMaxLineBytes)

		for scanner.Scan() {
			trimmed := strings.TrimSpace(scanner.Text())
			if trimmed == "" {
				continue
			}

			start := strings.Index(trimmed, "{")
			end := strings.LastIndex(trimmed, "}")
			if start != -1 && end != -1 && end > start {
				trimmed = trimmed[start : end+1]
			}

			if !isJSONLogLine(trimmed) {
				continue
			}

			store([]fetcher.LogEntry{fetcher.ParseLogLine(trimmed)})
		}

		// Scan stops for good on the first over-long line or read error, so
		// the stream is dead from here on. Without this the TUI would keep
		// showing the last entries as if logs were still flowing.
		msg := "stdin log stream ended"
		if err := scanner.Err(); err != nil {
			msg = "stdin log stream stopped: " + err.Error()
		}
		runtimeBuf.Append(fetcher.LogEntry{
			Timestamp: time.Now(),
			Level:     "error",
			Logger:    "ember.stdin",
			Message:   msg,
		})
	}()
}

// stdinMaxLineBytes caps a single log line. Caddy access logs stay well under
// it; the ceiling is there so a non-log stream piped in by mistake cannot make
// the scanner buffer grow without bound.
const stdinMaxLineBytes = 1024 * 1024

func isJSONLogLine(line string) bool {
	if !strings.HasPrefix(line, "{") || !strings.HasSuffix(line, "}") {
		return false
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		return false
	}
	_, hasLevel := m["level"]
	_, hasTS := m["ts"]
	_, hasMsg := m["msg"]
	_, hasLogger := m["logger"]
	return hasLevel || hasTS || hasMsg || hasLogger
}

var sinkWatchdogInterval = 30 * time.Second

// startNetListener opens a TCP listener and asks Caddy to push access logs
// into it via a hot-registered sink. A background watchdog re-registers the
// sink if Caddy is reloaded (which wipes runtime config) or was not reachable
// at startup. Returns ok=false only when the local TCP bind fails or the
// fetcher is not an HTTPFetcher.
func startNetListener(addr string, f fetcher.Fetcher, uiCfg *ui.Config) (func(), bool) {
	noop := func() {}
	hf, ok := f.(*fetcher.HTTPFetcher)
	if !ok {
		return noop, false
	}

	accessBuf, runtimeBuf, routeAgg, store := newLogBuffers()
	advertiseAddr, cleanup, ok := receiveCaddyLogs(addr, hf, fetcher.TUILogSinks, store, warnIfPublicListener)
	if !ok {
		return noop, false
	}
	uiCfg.LogBuffer = accessBuf
	uiCfg.RuntimeLogBuffer = runtimeBuf
	uiCfg.RouteAggregator = routeAgg
	uiCfg.LogSource = "net " + advertiseAddr
	return func() {
		if err := cleanup(); err != nil {
			slog.Warn("logs stopped: Caddy not fully restored", "err", err)
		}
	}, true
}

func newLogBuffers() (*model.LogBuffer, *model.LogBuffer, *model.RouteAggregator, func([]fetcher.LogEntry)) {
	accessBuf := model.NewLogBuffer(0)
	runtimeBuf := model.NewLogBuffer(0)
	routeAgg := model.NewRouteAggregator()
	return accessBuf, runtimeBuf, routeAgg, func(batch []fetcher.LogEntry) {
		for _, e := range batch {
			if e.IsAccessLog() {
				accessBuf.Append(e)
				// Track in the aggregator too so route counts survive ring-
				// buffer wraparound: the buffer caps at 10 000 entries, but
				// the By Route view should reflect the full session.
				routeAgg.Track(e)
			} else {
				runtimeBuf.Append(e)
			}
		}
	}
}

func startRemoteLogs(rf *fetcher.RemoteFetcher, page *fetcher.RemoteLogs, refusal error, uiCfg *ui.Config) func() {
	accessBuf, runtimeBuf, routeAgg, store := newLogBuffers()
	uiCfg.LogBuffer, uiCfg.RuntimeLogBuffer, uiCfg.RouteAggregator = accessBuf, runtimeBuf, routeAgg
	if refusal != nil {
		runtimeBuf.Append(remoteLogsStopped(refusal))
		return func() {}
	}
	// At least every second, so the daemon's lease never lapses.
	ticker := time.NewTicker(min(max(uiCfg.Interval, minInterval), time.Second))
	ctx, cancel := context.WithCancel(context.Background())
	var done sync.WaitGroup
	done.Go(func() {
		defer ticker.Stop()
		var err error
		var epoch int64
		next := int64(-1)
		for !errors.As(err, new(fetcher.RefusedError)) {
			if err == nil {
				store(page.Entries)
				epoch, next = page.Epoch, page.Next
			}
			if err != nil || len(page.Entries) < fetcher.MaxRemoteLogs {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
			page, err = rf.FetchLogs(ctx, epoch, next)
		}
		runtimeBuf.Append(remoteLogsStopped(err))
	})
	return func() {
		cancel()
		done.Wait()
	}
}

func remoteLogsStopped(err error) fetcher.LogEntry {
	return fetcher.LogEntry{
		Timestamp: time.Now(),
		Level:     "error",
		Logger:    "ember.remote",
		Message:   "remote log stream stopped: " + err.Error(),
	}
}

func receiveCaddyLogs(addr string, hf *fetcher.HTTPFetcher, sinks fetcher.LogSinks, onBatch func([]fetcher.LogEntry), warn func(string)) (string, func() error, bool) {
	noop := func() error { return nil }

	// Try to bind directly on the requested address. When the host part
	// cannot be resolved locally (e.g. "host.docker.internal:9210"), fall
	// back to binding on just the port and advertise the original address
	// to Caddy so a containerised Caddy can reach the host.
	var advertiseAddr string
	ln, err := fetcher.NewLogNetListener(addr)
	if err != nil {
		_, port, splitErr := net.SplitHostPort(addr)
		if splitErr != nil {
			return "", noop, false
		}
		ln, err = fetcher.NewLogNetListener(":" + port)
		if err != nil {
			return "", noop, false
		}
		advertiseAddr = addr
	}
	if advertiseAddr == "" {
		advertiseAddr = ln.Addr()
	}
	warn(ln.Addr())

	// Registering replaces an existing sink with the new definition. A stale
	// entry left by a prior crash (pointing at a dead port) is overwritten
	// here, so no defensive DELETE is needed. If Caddy is not yet reachable
	// (e.g. Ember started first), the watchdog retries periodically until it
	// succeeds.
	//
	// Two sinks share the same TCP listener: __ember__ (access logs, via
	// include) and __ember_runtime__ (everything else, via exclude). Caddy
	// opens one connection per sink; the listener handles both transparently
	// and onBatch routes entries by logger name.
	regCtx, regCancel := context.WithTimeout(context.Background(), 3*time.Second)
	_ = hf.RegisterAccessLogSink(regCtx, sinks.Access, advertiseAddr)
	_ = hf.RegisterRuntimeLogSink(regCtx, sinks.Runtime, advertiseAddr)
	regCancel()

	// Caddy only emits access logs when a server has a `logs` block. Without
	// this step the access sink would receive nothing, defeating the
	// zero-config promise. Runtime logs are always emitted so no equivalent
	// step is needed for them. enableAccessLogs records which servers we
	// touched so we can undo only those at cleanup.
	enabled := enableAccessLogs(hf)

	ctx, cancel := context.WithCancel(context.Background())
	var listenerDone sync.WaitGroup
	listenerDone.Go(func() {
		ln.Start(ctx, onBatch)
	})

	// Watchdog: re-registers both sinks and access-logs blocks periodically.
	// Covers both Caddy reloads (which wipe runtime config) and late Caddy
	// starts (where the initial registration could not reach the admin API).
	// A sink pointing at another Ember's listener is retried too: registration
	// takes it over once nothing accepts connections there.
	// `enabled` is only read/written by this single goroutine; the cleanup
	// closure reads it after watchdogDone.Wait(), which provides the
	// happens-before guarantee — no mutex needed.
	watchdogCtx, stopWatchdog := context.WithCancel(ctx)
	var watchdogDone sync.WaitGroup
	watchdogDone.Go(func() {
		ticker := time.NewTicker(sinkWatchdogInterval)
		defer ticker.Stop()
		for {
			select {
			case <-watchdogCtx.Done():
				return
			case <-ticker.C:
				checkCtx, checkCancel := context.WithTimeout(watchdogCtx, 3*time.Second)
				accessAddr, _ := hf.LogSinkAddress(checkCtx, sinks.Access)
				runtimeAddr, _ := hf.LogSinkAddress(checkCtx, sinks.Runtime)
				checkCancel()
				if accessAddr != advertiseAddr {
					reregCtx, reregCancel := context.WithTimeout(watchdogCtx, 3*time.Second)
					_ = hf.RegisterAccessLogSink(reregCtx, sinks.Access, advertiseAddr)
					reregCancel()
				}
				if runtimeAddr != advertiseAddr {
					reregCtx, reregCancel := context.WithTimeout(watchdogCtx, 3*time.Second)
					_ = hf.RegisterRuntimeLogSink(reregCtx, sinks.Runtime, advertiseAddr)
					reregCancel()
				}
				// Always retry enableAccessLogs when the enabled list
				// is empty: the sink may have been registered on a
				// prior tick but enableAccessLogs may have failed
				// (e.g. Caddy's server list was not ready yet).
				if accessAddr == "" || len(enabled) == 0 || accessLogsRemoved(watchdogCtx, hf, enabled) {
					enabled = mergeEnabled(enabled, enableAccessLogs(hf))
				}
			}
		}
	})

	return advertiseAddr, func() error {
		stopWatchdog()
		watchdogDone.Wait()
		var errs []error
		// Each DELETE reloads Caddy's config, and the reload logs to the sinks
		// still registered while holding the config lock: a write to a peer
		// that stopped reading blocks it, and the admin API with it.
		for _, name := range []string{sinks.Access, sinks.Runtime} {
			errs = append(errs, unregisterSink(func(ctx context.Context) error {
				// A sink pointing elsewhere is another running Ember's,
				// which registration left in place.
				if addr, err := hf.LogSinkAddress(ctx, name); err == nil && addr != advertiseAddr {
					return nil
				}
				return hf.UnregisterLogSink(ctx, name)
			}))
		}
		// Every Ember on the same Caddy claims each empty logs block, so the
		// last one out removes it. Our own sinks are gone by now, so two
		// Embers quitting together cannot both keep it.
		if len(enabled) > 0 && !otherEmberUsesAccessLogs(hf, advertiseAddr) {
			errs = append(errs, restoreAccessLogs(hf, enabled))
		}
		cancel()
		ln.Close()
		// Start only returns once every connection handler has.
		listenerDone.Wait()
		return errors.Join(errs...)
	}, true
}

// unregisterSink calls fn with a fresh 3s timeout. Each sink gets its own
// budget so a slow first call cannot starve the second.
func unregisterSink(fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return fn(ctx)
}

// enableAccessLogs walks every HTTP server known to Caddy and turns on access
// logging on those that did not already have a `logs` block. Returns the list
// of server names we modified, so restoreAccessLogs can undo only that subset.
func enableAccessLogs(hf *fetcher.HTTPFetcher) []string {
	servers := hf.ServerNames()
	if len(servers) == 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		servers = hf.FetchServerNames(ctx)
	}
	var enabled []string
	for _, name := range servers {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		ok, err := hf.EnableServerAccessLogs(ctx, name)
		cancel()
		if err == nil && ok {
			enabled = append(enabled, name)
		}
	}
	return enabled
}

// accessLogsRemoved reports whether a server we turned access logs on for has
// lost its logs block since, as when another Ember restores it on its way out.
func accessLogsRemoved(ctx context.Context, hf *fetcher.HTTPFetcher, names []string) bool {
	for _, name := range names {
		checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		has, err := hf.HasServerLogs(checkCtx, name)
		cancel()
		if err == nil && !has {
			return true
		}
	}
	return false
}

// mergeEnabled folds a retry's result into the servers already recorded.
// Replacing the list would let one failed retry erase what cleanup has to undo.
func mergeEnabled(existing, added []string) []string {
	for _, name := range added {
		if !slices.Contains(existing, name) {
			existing = append(existing, name)
		}
	}
	return existing
}

// otherEmberUsesAccessLogs reports whether a running Ember, other than the one
// listening on advertiseAddr, still has an access sink in Caddy.
func otherEmberUsesAccessLogs(hf *fetcher.HTTPFetcher, advertiseAddr string) bool {
	for _, name := range []string{fetcher.TUILogSinks.Access, fetcher.DaemonLogSinks.Access} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		inUse, _ := hf.LogSinkInUse(ctx, name, advertiseAddr)
		cancel()
		if inUse {
			return true
		}
	}
	return false
}

func restoreAccessLogs(hf *fetcher.HTTPFetcher, names []string) error {
	var errs []error
	for _, name := range names {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := hf.RestoreServerAccessLogs(ctx, name); err != nil {
			errs = append(errs, fmt.Errorf("server %s: %w", name, err))
		}
		cancel()
	}
	return errors.Join(errs...)
}

// warnIfPublicListener prints a stderr warning when the log listener ends up
// bound on a non-loopback address. Access logs contain hostnames, URIs and
// remote IPs: a 0.0.0.0 bind exposes that content to anyone on the network.
// This runs before the TUI starts so the message is visible.
func warnIfPublicListener(addr string) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return
	}
	if ip.IsLoopback() {
		return
	}
	fmt.Fprintf(os.Stderr,
		"warning: log listener bound on %s -- access log contents will be readable by any host that can reach this port\n",
		addr)
}

// isLocalAdminAddr reports whether the configured Caddy admin address points
// at the same host. Used to decide whether we can hand Caddy a loopback
// listener address.
func isLocalAdminAddr(addr string) bool {
	if fetcher.IsUnixAddr(addr) {
		return true
	}
	host := addr
	// Only strip the path after the host when a real scheme was present: a
	// raw input like "/10.0.0.5" (no scheme) has no URL path to strip, and
	// cutting at the first slash would reduce it to "" which matches the
	// loopback case. That would falsely classify a garbage address as local
	// and expose logs on a loopback listener Caddy cannot reach.
	schemeTrimmed := false
	for _, prefix := range []string{"http://", "https://"} {
		if rest, ok := strings.CutPrefix(host, prefix); ok {
			host = rest
			schemeTrimmed = true
			break
		}
	}
	if schemeTrimmed {
		if i := strings.Index(host, "/"); i >= 0 {
			host = host[:i]
		}
		// "http://" or "http:///foo": a scheme without an authority is
		// malformed. Refuse to auto-bind a loopback listener rather than
		// falling through to the empty-host "local" branch.
		if host == "" {
			return false
		}
	}
	// SplitHostPort understands bracketed IPv6 like [::1]:2019. When the
	// address has no port, it fails: in that case the whole string is the
	// host (after stripping brackets).
	//
	// SplitHostPort is lenient about the port value (it only splits on the
	// last colon). ":10.0.0.5" parses as host="" port="10.0.0.5", which would
	// otherwise fall into the empty-host "local" branch. A non-numeric port
	// is a signal the whole string is malformed, not a loopback address.
	if h, p, err := net.SplitHostPort(host); err == nil {
		if _, perr := strconv.ParseUint(p, 10, 16); perr != nil {
			return false
		}
		host = h
	} else {
		host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	}
	switch host {
	case "", "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}
