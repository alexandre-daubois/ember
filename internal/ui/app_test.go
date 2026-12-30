package ui

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alexandre-daubois/ember/internal/fetcher"
	"github.com/alexandre-daubois/ember/internal/model"
	"github.com/alexandre-daubois/ember/pkg/plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newAppWithThreads(threads []fetcher.ThreadDebugState) *App {
	snap := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{
			ThreadDebugStates: threads,
		},
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	}
	app := &App{
		activeTab:     tabFrankenPHP,
		tabs:          []tab{tabCaddy, tabFrankenPHP},
		tabStates:     map[tab]*tabState{tabCaddy: {}, tabFrankenPHP: {}},
		hasFrankenPHP: true,
		history:       newHistoryStore(),
	}
	app.state.Update(snap)
	return app
}

func TestFilteredThreads_NoFilter(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Worker PHP Thread"},
		{Index: 1, Name: "Regular PHP Thread"},
	})

	result := app.filteredThreads()
	assert.Len(t, result, 2)
}

func TestFilteredThreads_ByName(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Worker PHP Thread - /app/worker.php"},
		{Index: 1, Name: "Regular PHP Thread"},
		{Index: 2, Name: "Worker PHP Thread - /app/api.php"},
	})
	app.filter = "worker"

	result := app.filteredThreads()
	assert.Len(t, result, 2)
}

func TestFilteredThreads_ByState(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Thread 0", State: "ready"},
		{Index: 1, Name: "Thread 1", State: "busy"},
		{Index: 2, Name: "Thread 2", State: "ready"},
	})
	app.filter = "ready"

	result := app.filteredThreads()
	assert.Len(t, result, 2)
}

func TestFilteredThreads_CaseInsensitive(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Worker PHP Thread"},
		{Index: 1, Name: "Regular PHP Thread"},
	})
	app.filter = "WORKER"

	result := app.filteredThreads()
	assert.Len(t, result, 1)
}

func TestFilteredThreads_ByMethod(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Thread 0", CurrentMethod: "GET"},
		{Index: 1, Name: "Thread 1", CurrentMethod: "POST"},
		{Index: 2, Name: "Thread 2", CurrentMethod: ""},
	})
	app.filter = "post"

	result := app.filteredThreads()
	assert.Len(t, result, 1)
	assert.Equal(t, "POST", result[0].CurrentMethod)
}

func TestFilteredThreads_ByURI(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Thread 0", CurrentURI: "/api/users"},
		{Index: 1, Name: "Thread 1", CurrentURI: "/api/orders"},
		{Index: 2, Name: "Thread 2", CurrentURI: ""},
	})
	app.filter = "users"

	result := app.filteredThreads()
	assert.Len(t, result, 1)
	assert.Equal(t, "/api/users", result[0].CurrentURI)
}

func TestFilteredThreads_ByPartialURI(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Thread 0", CurrentURI: "/api/v1/users/123"},
		{Index: 1, Name: "Thread 1", CurrentURI: "/api/v1/orders"},
		{Index: 2, Name: "Thread 2", CurrentURI: "/health"},
	})
	app.filter = "/api/v1"

	result := app.filteredThreads()
	assert.Len(t, result, 2)
}

func TestFilteredThreads_MethodCaseInsensitive(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Thread 0", CurrentMethod: "GET"},
		{Index: 1, Name: "Thread 1", CurrentMethod: "POST"},
	})
	app.filter = "get"

	result := app.filteredThreads()
	assert.Len(t, result, 1)
	assert.Equal(t, 0, result[0].Index)
}

func TestFilteredThreads_MatchesAnyField(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Worker PHP Thread", CurrentMethod: "POST", CurrentURI: "/upload"},
		{Index: 1, Name: "Regular PHP Thread", CurrentMethod: "GET", CurrentURI: "/api"},
		{Index: 2, Name: "Regular PHP Thread", State: "inactive"},
	})

	app.filter = "worker"
	assert.Len(t, app.filteredThreads(), 1, "should match by name")

	app.filter = "upload"
	assert.Len(t, app.filteredThreads(), 1, "should match by URI")

	app.filter = "post"
	assert.Len(t, app.filteredThreads(), 1, "should match by method")

	app.filter = "inactive"
	assert.Len(t, app.filteredThreads(), 1, "should match by state")
}

func TestFilteredThreads_NoMatch(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Worker PHP Thread"},
	})
	app.filter = "xyz"

	result := app.filteredThreads()
	assert.Empty(t, result)
}

func TestBackgroundColorMsg_SwitchesPalette(t *testing.T) {
	t.Cleanup(func() { hasDarkBackground = true })
	rgba := func(c color.Color) [4]uint32 {
		r, g, b, a := c.RGBA()
		return [4]uint32{r, g, b, a}
	}
	app := &App{}

	app.Update(tea.BackgroundColorMsg{Color: lipgloss.Color("#FFFFFF")})
	assert.Equal(t, rgba(ember.light), rgba(ember), "a light background must select the light palette")

	app.Update(tea.BackgroundColorMsg{Color: lipgloss.Color("#000000")})
	assert.Equal(t, rgba(ember.dark), rgba(ember), "a dark background must select the dark palette")
}

func TestGraphToggle(t *testing.T) {
	app := &App{mode: viewList}

	app.handleListKey(tea.KeyPressMsg{Code: 'g', Text: "g"})
	assert.Equal(t, viewGraph, app.mode, "pressing g should switch to graph view")
	assert.Equal(t, viewList, app.prevMode, "prevMode should remember list")
}

func TestGraphEscReturns(t *testing.T) {
	app := &App{mode: viewGraph, prevMode: viewGraph}

	app.handleGraphKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode, "Esc should return to the list even after help overwrote prevMode")
}

func TestGraphGReturns(t *testing.T) {
	app := &App{mode: viewGraph, prevMode: viewGraph}

	app.handleGraphKey(tea.KeyPressMsg{Code: 'g', Text: "g"})
	assert.Equal(t, viewList, app.mode, "g should return to the list even after help overwrote prevMode")
}

func TestInit_MarksTheFirstFetchInFlight(t *testing.T) {
	app := NewApp(noOpFetcher{}, Config{Interval: time.Second})

	require.NotNil(t, app.Init())

	assert.True(t, app.fetching,
		"Init dispatches a fetch, so the first tick must not start a second one")
}

func TestInit_TickFetchesAgainOnceTheFirstFetchLands(t *testing.T) {
	app := NewApp(noOpFetcher{}, Config{Interval: time.Second})
	app.Init()

	_, _ = app.Update(fetchMsg{snap: &fetcher.Snapshot{}})
	require.False(t, app.fetching)

	_, _ = app.Update(tickMsg{})
	assert.True(t, app.fetching, "the guard must not wedge polling shut")
}

func TestFetchMsg_SkipsWhenAlreadyFetching(t *testing.T) {
	app := &App{fetching: true}
	_, cmd := app.Update(tickMsg{})

	assert.True(t, app.fetching, "fetching should remain true")
	assert.NotNil(t, cmd, "should still return a tick cmd")
}

func TestFetchMsg_SetsFetchingFlag(t *testing.T) {
	app := &App{}

	assert.False(t, app.fetching)
	_, _ = app.Update(tickMsg{})
	assert.True(t, app.fetching, "fetching should be true after tick starts a fetch")
}

func TestFetchMsg_ClearsFetchingFlag(t *testing.T) {
	app := &App{fetching: true}

	_, _ = app.Update(fetchMsg{snap: &fetcher.Snapshot{}})
	assert.False(t, app.fetching, "fetching should be false after fetchMsg received")
}

func TestFetchMsg_RecoveryFromStaleZerosRPS(t *testing.T) {
	threads := []fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}}
	snap := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{ThreadDebugStates: threads},
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	}

	app := &App{
		stale: true,
	}
	app.state.Update(snap) // seed initial state

	recovery := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{ThreadDebugStates: threads},
		Metrics: fetcher.MetricsSnapshot{
			Workers: map[string]*fetcher.WorkerMetrics{
				"w": {RequestCount: 200000000},
			},
		},
	}

	app.Update(fetchMsg{snap: recovery})

	assert.False(t, app.stale, "should no longer be stale")
	assert.Zero(t, app.state.Derived.RPS, "RPS should be 0 on first tick after stale recovery")
	assert.Zero(t, app.state.Derived.AvgTime, "AvgTime should be 0 on first tick after stale recovery")
}

func TestFetchMsg_UpstreamsAloneCountAsFreshData(t *testing.T) {
	// Previous snapshot had HTTP metrics; next snapshot has only upstream
	// health (e.g. Caddy restarted, reverse_proxy configured but no traffic
	// yet, so HTTP counters are zero). Without upstream-aware freshness
	// detection this enters the stale branch and skips state.Update(), which
	// freezes UpstreamDerived.
	prev := &fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{
			Workers:        map[string]*fetcher.WorkerMetrics{},
			HasHTTPMetrics: true,
		},
	}
	app := &App{
		history:   newHistoryStore(),
		viewTime:  time.Now(),
		tabs:      []tab{tabCaddy, tabConfig, tabCertificates},
		activeTab: tabCaddy,
		tabStates: map[tab]*tabState{
			tabCaddy:        {},
			tabConfig:       {},
			tabCertificates: {},
		},
		downSince: make(map[string]time.Time),
	}
	app.state.Update(prev)

	next := &fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{
			Workers: map[string]*fetcher.WorkerMetrics{},
			Upstreams: map[string]*fetcher.UpstreamMetrics{
				"10.0.0.1:8080": {Address: "10.0.0.1:8080", Healthy: 0},
			},
		},
	}
	app.Update(fetchMsg{snap: next})

	assert.False(t, app.stale, "upstream-only snapshot must be treated as fresh data")
	require.Len(t, app.state.UpstreamDerived, 1, "UpstreamDerived should be recomputed from the new snapshot")
	assert.False(t, app.state.UpstreamDerived[0].Healthy)
}

func TestFetchMsg_SamplesBusyThreadMemoryIntoRouteAggregator(t *testing.T) {
	agg := model.NewRouteAggregator()
	agg.Track(fetcher.LogEntry{
		Timestamp: time.Now(),
		Logger:    "http.log.access.log0",
		Method:    "GET",
		URI:       "/users/1",
		Status:    200,
	})

	app := &App{
		history:         newHistoryStore(),
		viewTime:        time.Now(),
		tabs:            []tab{tabCaddy},
		activeTab:       tabCaddy,
		tabStates:       map[tab]*tabState{tabCaddy: {}},
		downSince:       make(map[string]time.Time),
		routeAggregator: agg,
	}

	snap := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{ThreadDebugStates: []fetcher.ThreadDebugState{
			{Index: 0, IsBusy: true, CurrentMethod: "GET", CurrentURI: "/users/42", MemoryUsage: 50 << 20},
			// Idle thread retaining its last request: must not be sampled,
			// otherwise the same route gains a sample at every poll.
			{Index: 1, IsBusy: false, CurrentMethod: "GET", CurrentURI: "/users/43", MemoryUsage: 40 << 20},
		}},
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	}
	_, _ = app.Update(fetchMsg{snap: snap})

	stats := agg.Snapshot()
	require.Len(t, stats, 1)
	assert.Equal(t, 1, stats[0].MemSamples, "only the busy thread must contribute a sample")
	assert.Equal(t, int64(50<<20), stats[0].MemMaxBytes)
}

func TestFetchMsg_EmptySnapshotAfterDataMarksStale(t *testing.T) {
	// Guard the complement of the previous test: when nothing is present
	// (no threads, no HTTP, no upstreams) we must still enter the stale
	// branch, otherwise the connection-lost warning never fires.
	prev := &fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{
			Workers:        map[string]*fetcher.WorkerMetrics{},
			HasHTTPMetrics: true,
		},
	}
	app := &App{
		history:   newHistoryStore(),
		viewTime:  time.Now(),
		lastFresh: time.Now(),
	}
	app.state.Update(prev)

	empty := &fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	}
	app.Update(fetchMsg{snap: empty})

	assert.True(t, app.stale, "snapshot with no data at all must flip to stale")
}

func TestFetchMsg_RecoveryFromStaleResetsPercentiles(t *testing.T) {
	threads := []fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}}
	snap := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{ThreadDebugStates: threads},
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	}

	app := &App{
		stale: true,
	}
	app.state.Update(snap)

	recovery := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{ThreadDebugStates: threads},
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	}

	app.Update(fetchMsg{snap: recovery})

	assert.False(t, app.stale)
	assert.False(t, app.state.Derived.HasPercentiles)
}

func TestMemHistory_PopulatedOnFetch(t *testing.T) {
	threads := []fetcher.ThreadDebugState{
		{Index: 0, IsWaiting: true, MemoryUsage: 5 * 1024 * 1024},
		{Index: 1, IsBusy: true, MemoryUsage: 10 * 1024 * 1024},
	}
	snap := &fetcher.Snapshot{
		Threads:   fetcher.ThreadsResponse{ThreadDebugStates: threads},
		Metrics:   fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
		FetchedAt: time.Now(),
	}
	app := &App{
		history: newHistoryStore(),
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	})

	app.Update(fetchMsg{snap: snap})

	assert.Len(t, app.history.mem[0], 1)
	assert.Len(t, app.history.mem[1], 1)
	assert.Equal(t, int64(5*1024*1024), app.history.mem[0][0])
	assert.Equal(t, int64(10*1024*1024), app.history.mem[1][0])
}

func TestMemHistory_CappedAtMax(t *testing.T) {
	app := &App{
		history: newHistoryStore(),
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	})

	for i := 0; i < memHistorySize+20; i++ {
		snap := &fetcher.Snapshot{
			Threads: fetcher.ThreadsResponse{
				ThreadDebugStates: []fetcher.ThreadDebugState{
					{Index: 0, MemoryUsage: int64(i) * 1024 * 1024},
				},
			},
			Metrics:   fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
			FetchedAt: time.Now(),
		}
		app.Update(fetchMsg{snap: snap})
	}

	assert.Len(t, app.history.mem[0], memHistorySize)
}

func TestMemHistory_SkipsZeroMemory(t *testing.T) {
	app := &App{
		history: newHistoryStore(),
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	})

	snap := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{
			ThreadDebugStates: []fetcher.ThreadDebugState{
				{Index: 0, MemoryUsage: 0},
			},
		},
		Metrics:   fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
		FetchedAt: time.Now(),
	}
	app.Update(fetchMsg{snap: snap})

	assert.Empty(t, app.history.mem[0])
}

func TestPrevThreadMemory(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, MemoryUsage: 5 * 1024 * 1024},
		{Index: 1, MemoryUsage: 10 * 1024 * 1024},
	})

	snap2 := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{
			ThreadDebugStates: []fetcher.ThreadDebugState{
				{Index: 0, MemoryUsage: 6 * 1024 * 1024},
				{Index: 1, MemoryUsage: 12 * 1024 * 1024},
			},
		},
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	}
	app.state.Update(snap2)

	prev := app.prevThreadMemory()
	assert.Equal(t, int64(5*1024*1024), prev[0])
	assert.Equal(t, int64(10*1024*1024), prev[1])
}

func TestPrevThreadMemory_NilWhenNoPrevious(t *testing.T) {
	app := &App{}
	assert.Nil(t, app.prevThreadMemory())
}

func TestOnStateUpdate_CalledOnFetch(t *testing.T) {
	var called bool
	app := &App{
		history: newHistoryStore(),
		config: Config{
			OnStateUpdate: func(s model.State, _ []plugin.PluginExport) {
				called = true
			},
		},
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	})

	snap := &fetcher.Snapshot{
		Threads:   fetcher.ThreadsResponse{ThreadDebugStates: []fetcher.ThreadDebugState{{Index: 0}}},
		Metrics:   fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
		FetchedAt: time.Now(),
	}
	app.Update(fetchMsg{snap: snap})

	assert.True(t, called, "OnStateUpdate should be called after fetchMsg")
}

func TestOnStateUpdate_NotCalledWhenNil(t *testing.T) {
	app := &App{
		history: newHistoryStore(),
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	})

	snap := &fetcher.Snapshot{
		Threads:   fetcher.ThreadsResponse{ThreadDebugStates: []fetcher.ThreadDebugState{{Index: 0}}},
		Metrics:   fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
		FetchedAt: time.Now(),
	}
	assert.NotPanics(t, func() {
		app.Update(fetchMsg{snap: snap})
	})
}

func TestFilteredThreads_Sorted(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 2, Name: "Thread 2"},
		{Index: 0, Name: "Thread 0"},
		{Index: 1, Name: "Thread 1"},
	})
	app.sortBy = model.SortByIndex

	result := app.filteredThreads()
	assert.Equal(t, 0, result[0].Index)
	assert.Equal(t, 1, result[1].Index)
	assert.Equal(t, 2, result[2].Index)
}

func TestEmptyFilterResults_FrankenPHP(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Worker PHP Thread"},
		{Index: 1, Name: "Regular PHP Thread"},
	})
	app.filter = "xyz"
	app.width = 120
	app.height = 40

	output := app.View().Content
	assert.Contains(t, output, "No matches")
}

func TestEmptyFilterResults_Caddy(t *testing.T) {
	app := &App{
		activeTab:     tabCaddy,
		tabs:          []tab{tabCaddy},
		tabStates:     map[tab]*tabState{tabCaddy: {}},
		hasFrankenPHP: false,
		history:       newHistoryStore(),
		width:         120,
		height:        40,
		filter:        "xyz",
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{
			HasHTTPMetrics: true,
			Workers:        map[string]*fetcher.WorkerMetrics{},
			Hosts: map[string]*fetcher.HostMetrics{
				"example.com": {RequestsTotal: 100},
			},
		},
	})

	output := app.View().Content
	assert.Contains(t, output, "No matches")
}

func TestView_UpstreamsPresentSuppressesConnectionError(t *testing.T) {
	app := &App{
		activeTab:    tabCaddy,
		tabs:         []tab{tabCaddy, tabUpstreams},
		tabStates:    map[tab]*tabState{tabCaddy: {}, tabUpstreams: {}},
		hasUpstreams: true,
		history:      newHistoryStore(),
		width:        120,
		height:       40,
	}
	// Caddy is reachable (healthy upstreams) but a partial fetch failed. The
	// full-screen connection error must not hide the real data.
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{
			Workers:   map[string]*fetcher.WorkerMetrics{},
			Upstreams: map[string]*fetcher.UpstreamMetrics{"backend:80": {Address: "backend:80", Healthy: 1}},
		},
		Errors: []string{"read process stats: permission denied"},
	})

	out := stripANSI(app.View().Content)
	assert.NotContains(t, out, "Cannot reach the Caddy admin API")
}

func TestView_NoDataWithErrorShowsConnectionError(t *testing.T) {
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy},
		tabStates: map[tab]*tabState{tabCaddy: {}},
		history:   newHistoryStore(),
		width:     120,
		height:    40,
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
		Errors:  []string{"connection refused"},
	})

	out := stripANSI(app.View().Content)
	assert.Contains(t, out, "Cannot reach the Caddy admin API")
	assert.Contains(t, out, "connection refused")
}

func TestView_BottomDetailFitsWithinHeight(t *testing.T) {
	hosts := []model.HostDerived{{
		Host: "a.com", RPS: 10, InFlight: 2,
		HasPercentiles: true, P50: 5, P90: 10, P95: 20, P99: 50, AvgTime: 8,
		StatusCodes: map[int]float64{200: 5, 404: 1, 500: 1},
		MethodRates: map[string]float64{"GET": 8, "POST": 2},
	}}
	for _, h := range []int{24, 30} {
		app := newAppWithHosts(hosts)
		app.width = 100 // below detailSideThreshold -> stacked layout
		app.height = h
		app.mode = viewDetail
		app.cursor = 0
		lines := strings.Count(app.View().Content, "\n") + 1
		assert.LessOrEqualf(t, lines, h,
			"host detail panel must not push content past the %d-line terminal", h)
	}

	for _, h := range []int{24, 30} {
		app := newAppWithThreads(make([]fetcher.ThreadDebugState, 5))
		app.width = 100
		app.height = h
		app.mode = viewDetail
		app.cursor = 0
		lines := strings.Count(app.View().Content, "\n") + 1
		assert.LessOrEqualf(t, lines, h,
			"thread detail panel must not push content past the %d-line terminal", h)
	}
}

func TestEnter_EmptyListStaysInList(t *testing.T) {
	app := newAppWithHosts(nil)
	app.mode = viewList
	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, viewList, app.mode, "Enter on an empty host list must not enter detail mode")

	app2 := newAppWithThreads(nil)
	app2.mode = viewList
	app2.handleListKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, viewList, app2.mode, "Enter on an empty thread list must not enter detail mode")
}

func TestHandleFilterKey_AcceptsNonASCII(t *testing.T) {
	app := &App{mode: viewFilter}

	app.handleFilterKey(tea.KeyPressMsg{Code: 'é', Text: "é"})
	app.handleFilterKey(tea.KeyPressMsg{Code: 'à', Text: "à"})
	assert.Equal(t, "éà", app.filter, "multi-byte runes must be accepted into the filter")

	// Backspace must drop the last rune, not a single byte (which would corrupt
	// the multi-byte character).
	app.handleFilterKey(tea.KeyPressMsg{Code: tea.KeyBackspace})
	assert.Equal(t, "é", app.filter, "backspace must remove a whole rune")
}

func TestHome_GoesToStart(t *testing.T) {
	app := newAppWithThreads(make([]fetcher.ThreadDebugState, 10))
	app.cursor = 5

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyHome})
	assert.Equal(t, 0, app.cursor)
}

func TestEnd_GoesToEnd(t *testing.T) {
	threads := make([]fetcher.ThreadDebugState, 10)
	for i := range threads {
		threads[i] = fetcher.ThreadDebugState{Index: i}
	}
	app := newAppWithThreads(threads)
	app.cursor = 0

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyEnd})
	assert.Equal(t, 9, app.cursor)
}

func TestPgDown_MovesByPage(t *testing.T) {
	threads := make([]fetcher.ThreadDebugState, 30)
	for i := range threads {
		threads[i] = fetcher.ThreadDebugState{Index: i}
	}
	app := newAppWithThreads(threads)
	app.cursor = 0
	app.height = 20

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyPgDown})
	assert.Equal(t, app.pageSize(), app.cursor)
}

func TestPgUp_ClampsToZero(t *testing.T) {
	threads := make([]fetcher.ThreadDebugState, 10)
	for i := range threads {
		threads[i] = fetcher.ThreadDebugState{Index: i}
	}
	app := newAppWithThreads(threads)
	app.cursor = 3
	app.height = 40

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyPgUp})
	assert.Equal(t, 0, app.cursor)
}

func TestHome_DetailMode(t *testing.T) {
	app := newAppWithThreads(make([]fetcher.ThreadDebugState, 10))
	app.cursor = 5
	app.mode = viewDetail

	app.handleDetailKey(tea.KeyPressMsg{Code: tea.KeyHome})
	assert.Equal(t, 0, app.cursor)
}

func TestEnd_DetailMode(t *testing.T) {
	threads := make([]fetcher.ThreadDebugState, 10)
	for i := range threads {
		threads[i] = fetcher.ThreadDebugState{Index: i}
	}
	app := newAppWithThreads(threads)
	app.cursor = 0
	app.mode = viewDetail

	app.handleDetailKey(tea.KeyPressMsg{Code: tea.KeyEnd})
	assert.Equal(t, 9, app.cursor)
}

func TestHelpToggle(t *testing.T) {
	app := &App{mode: viewList}

	app.handleListKey(tea.KeyPressMsg{Code: '?', Text: "?"})
	assert.Equal(t, viewHelp, app.mode, "pressing ? should switch to help view")
	assert.Equal(t, viewList, app.prevMode, "prevMode should remember list")
}

func TestHelpEscReturns(t *testing.T) {
	app := &App{mode: viewHelp, prevMode: viewList}

	app.handleHelpKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode, "Esc should return to previous view")
}

func TestGraphQReturns(t *testing.T) {
	app := &App{mode: viewGraph, prevMode: viewList}

	_, cmd := app.handleGraphKey(tea.KeyPressMsg{Code: 'q', Text: "q"})
	assert.Nil(t, cmd, "q in graph view should not quit")
	assert.Equal(t, viewList, app.mode, "q should return to the list")
}

func TestGraphQReturnsToListAfterHelp(t *testing.T) {
	app := &App{mode: viewList}

	for _, r := range "g?q" {
		app.handleKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	require.Equal(t, viewGraph, app.mode, "q in help opened from the graphs should return to the graphs")

	_, cmd := app.handleKey(tea.KeyPressMsg{Code: 'q', Text: "q"})
	assert.Nil(t, cmd)
	assert.Equal(t, viewList, app.mode, "q in the graphs should return to the list even after help overwrote prevMode")
}

func TestGraphCtrlCQuits(t *testing.T) {
	app := &App{mode: viewGraph, prevMode: viewList}

	_, cmd := app.handleGraphKey(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	require.NotNil(t, cmd, "ctrl+c in graph view should return a quit command")
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestHelpQReturns(t *testing.T) {
	app := &App{mode: viewHelp, prevMode: viewGraph}

	_, cmd := app.handleHelpKey(tea.KeyPressMsg{Code: 'q', Text: "q"})
	assert.Nil(t, cmd, "q in help view should not quit")
	assert.Equal(t, viewGraph, app.mode, "q should return to previous view")
}

func TestHelpCtrlCQuits(t *testing.T) {
	app := &App{mode: viewHelp, prevMode: viewList}

	_, cmd := app.handleHelpKey(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	require.NotNil(t, cmd, "ctrl+c in help view should return a quit command")
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestHelpFromDetailView(t *testing.T) {
	app := &App{mode: viewDetail}

	app.handleDetailKey(tea.KeyPressMsg{Code: '?', Text: "?"})
	assert.Equal(t, viewHelp, app.mode, "pressing ? from detail should switch to help view")
	assert.Equal(t, viewDetail, app.prevMode, "prevMode should remember detail")
}

func TestTabSwitch_TabKey(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}})
	assert.Equal(t, tabFrankenPHP, app.activeTab)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, tabCaddy, app.activeTab)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, tabFrankenPHP, app.activeTab)
}

func TestTabSwitch_ShiftTabKey(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}})
	assert.Equal(t, tabFrankenPHP, app.activeTab)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	assert.Equal(t, tabCaddy, app.activeTab)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	assert.Equal(t, tabFrankenPHP, app.activeTab)
}

func TestTabSwitch_ShiftTabReversesTab(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}})
	assert.Equal(t, tabFrankenPHP, app.activeTab)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, tabCaddy, app.activeTab)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	assert.Equal(t, tabFrankenPHP, app.activeTab, "Shift+Tab should reverse Tab direction")
}

func TestTabSwitch_ShiftTabPreservesCursorPerTab(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0}, {Index: 1}, {Index: 2},
	})
	app.cursor = 2

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	assert.Equal(t, 0, app.cursor, "Caddy tab should start at cursor 0")

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	assert.Equal(t, 2, app.cursor, "FrankenPHP tab should restore cursor")
}

func TestTabSwitch_NumberKeys(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}})

	app.handleListKey(tea.KeyPressMsg{Code: '1', Text: "1"})
	assert.Equal(t, tabCaddy, app.activeTab)

	app.handleListKey(tea.KeyPressMsg{Code: '2', Text: "2"})
	assert.Equal(t, tabFrankenPHP, app.activeTab)
}

func TestTabSwitch_PreservesCursorPerTab(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0}, {Index: 1}, {Index: 2},
	})
	app.cursor = 2

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, 0, app.cursor, "Caddy tab should start at cursor 0")

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, 2, app.cursor, "FrankenPHP tab should restore cursor")
}

func TestTabSwitch_PreservesFilterPerTab(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Worker PHP Thread - /app/w.php"},
	})
	app.filter = "worker"

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Empty(t, app.filter, "Caddy tab should start with empty filter")

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, "worker", app.filter, "FrankenPHP tab should restore filter")
}

func TestTabSwitch_Key2NoOpWithSingleTab(t *testing.T) {
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy},
		tabStates: map[tab]*tabState{tabCaddy: {}},
	}

	app.handleListKey(tea.KeyPressMsg{Code: '2', Text: "2"})
	assert.Equal(t, tabCaddy, app.activeTab)
}

func TestTabSelectMode_SwitchesViaT_Then_Digit(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}})
	// Synthetic 5-tab setup so digit 5 is in range.
	app.tabs = []tab{tabCaddy, tabFrankenPHP, tabConfig, tabCertificates, tabLogs}
	app.tabStates = map[tab]*tabState{
		tabCaddy: {}, tabFrankenPHP: {}, tabConfig: {}, tabCertificates: {}, tabLogs: {},
	}
	app.activeTab = tabCaddy

	app.handleListKey(tea.KeyPressMsg{Code: 't', Text: "t"})
	assert.True(t, app.pendingTabSelect, "t should enter tab-select mode")
	assert.Equal(t, tabCaddy, app.activeTab, "t alone must not switch tabs")

	app.handleListKey(tea.KeyPressMsg{Code: '5', Text: "5"})
	assert.False(t, app.pendingTabSelect, "digit should leave tab-select mode")
	assert.Equal(t, tabLogs, app.activeTab, "digit 5 should switch to 5th tab")
}

func TestTabSelectMode_EscCancels(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}})
	app.activeTab = tabCaddy

	app.handleListKey(tea.KeyPressMsg{Code: 't', Text: "t"})
	assert.True(t, app.pendingTabSelect)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, app.pendingTabSelect, "esc should leave tab-select mode")
	assert.Equal(t, tabCaddy, app.activeTab, "esc must not switch tabs")
}

func TestTabSelectMode_OutOfRangeIgnored(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}})
	// 2 tabs only; digit 9 is out of range.
	app.activeTab = tabCaddy

	app.handleListKey(tea.KeyPressMsg{Code: 't', Text: "t"})
	assert.True(t, app.pendingTabSelect)

	app.handleListKey(tea.KeyPressMsg{Code: '9', Text: "9"})
	assert.False(t, app.pendingTabSelect, "out-of-range digit should still leave the mode")
	assert.Equal(t, tabCaddy, app.activeTab, "out-of-range digit must not switch tabs")
}

func TestTabSelectMode_PluginConsumesT(t *testing.T) {
	// keyTrackingPlugin returns true from HandleKey: it consumes the `t`.
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: 't', Text: "t"})
	assert.Equal(t, "t", p.lastKey, "plugin should receive the t keystroke first")
	assert.False(t, app.pendingTabSelect, "plugin consumed t, no tab-select mode")
}

func TestPluginTab_DigitFallsThroughToTabSwitch(t *testing.T) {
	// stubPlugin.HandleKey returns false: it does NOT consume the digit. The
	// digit should fall through to the regular tab-switch behavior so plugins
	// without a digit handler don't break the keybinding.
	renderer := &stubPlugin{name: "myplugin"}
	cfg := Config{Plugins: []plugin.Plugin{renderer}}
	app := NewApp(nil, cfg)
	// NewApp builds tabs as [tabCaddy, tabLogs, tabConfig, tabCertificates, tabPluginBase].
	app.switchTab(tabPluginBase)
	require.Equal(t, tabPluginBase, app.activeTab, "test precondition: plugin tab active")

	app.handleListKey(tea.KeyPressMsg{Code: '1', Text: "1"})
	assert.Equal(t, tabCaddy, app.activeTab, "digit 1 should fall through to tab switch when plugin returns false")
}

func TestPluginTab_DigitConsumedByPlugin(t *testing.T) {
	// keyTrackingPlugin.HandleKey returns true: it consumes the digit. The
	// digit must NOT fall through to tab-switch — the plugin owns it.
	// Regression guard for the early `return a, nil` at app_keys.go:149.
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)
	require.Equal(t, tabPluginBase, app.activeTab, "test precondition: plugin tab active")

	app.handleListKey(tea.KeyPressMsg{Code: '1', Text: "1"})
	assert.Equal(t, "1", p.lastKey, "plugin should receive the digit first")
	assert.Equal(t, tabPluginBase, app.activeTab, "digit 1 must not switch tabs when plugin consumes it")
}

func TestEnableFrankenPHP_OnFetch(t *testing.T) {
	app := &App{
		activeTab:     tabCaddy,
		tabs:          []tab{tabCaddy, tabConfig, tabCertificates},
		tabStates:     map[tab]*tabState{tabCaddy: {}, tabConfig: {}, tabCertificates: {}},
		hasFrankenPHP: false,
		history:       newHistoryStore(),
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	})

	snap := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{
			ThreadDebugStates: []fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}},
		},
		Metrics:       fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
		HasFrankenPHP: true,
	}
	app.Update(fetchMsg{snap: snap})

	assert.True(t, app.hasFrankenPHP, "should enable FrankenPHP flag")
	assert.Equal(t, []tab{tabCaddy, tabFrankenPHP, tabConfig, tabCertificates}, app.tabs, "should insert FrankenPHP tab after Caddy")
	assert.NotNil(t, app.tabStates[tabFrankenPHP], "should initialize FrankenPHP tab state")
}

func TestHandleKey_DispatchesToFilter(t *testing.T) {
	app := &App{mode: viewFilter}
	app.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode, "handleKey should dispatch to handleFilterKey in filter mode")
}

func TestHandleKey_DispatchesToDetail(t *testing.T) {
	app := &App{mode: viewDetail}
	app.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode, "handleKey should dispatch to handleDetailKey in detail mode")
}

func TestHandleKey_DispatchesToConfirm(t *testing.T) {
	app := &App{mode: viewConfirmRestart}
	app.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode, "handleKey should dispatch to handleConfirmRestartKey in confirm mode")
}

func TestHandleKey_DispatchesToGraph(t *testing.T) {
	app := &App{mode: viewGraph, prevMode: viewList}
	app.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode, "handleKey should dispatch to handleGraphKey in graph mode")
}

func TestHandleKey_DispatchesToHelp(t *testing.T) {
	app := &App{mode: viewHelp, prevMode: viewList}
	app.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode, "handleKey should dispatch to handleHelpKey in help mode")
}

func TestHandleKey_DefaultToList(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0}, {Index: 1},
	})
	app.mode = viewList
	app.cursor = 0
	app.handleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, 1, app.cursor, "handleKey should dispatch to handleListKey by default")
}

func TestHandleFilterKey_EscCancelsFilter(t *testing.T) {
	app := &App{mode: viewFilter, filter: "test"}
	app.handleFilterKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode)
	assert.Empty(t, app.filter, "esc should clear filter")
}

func TestHandleFilterKey_EnterConfirmsFilter(t *testing.T) {
	app := &App{mode: viewFilter, filter: "test", cursor: 5}
	app.handleFilterKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, viewList, app.mode)
	assert.Equal(t, "test", app.filter, "enter should keep filter")
	assert.Equal(t, 0, app.cursor, "enter should reset cursor")
}

func TestHandleFilterKey_BackspaceRemovesLastChar(t *testing.T) {
	app := &App{mode: viewFilter, filter: "test"}
	app.handleFilterKey(tea.KeyPressMsg{Code: tea.KeyBackspace})
	assert.Equal(t, "tes", app.filter)
}

func TestHandleFilterKey_BackspaceOnEmptyFilter(t *testing.T) {
	app := &App{mode: viewFilter, filter: ""}
	app.handleFilterKey(tea.KeyPressMsg{Code: tea.KeyBackspace})
	assert.Empty(t, app.filter)
}

func TestHandleFilterKey_TypeCharacter(t *testing.T) {
	app := &App{mode: viewFilter, filter: "te", cursor: 5}
	app.handleFilterKey(tea.KeyPressMsg{Code: 's', Text: "s"})
	assert.Equal(t, "tes", app.filter)
	assert.Equal(t, 0, app.cursor, "typing should reset cursor")
}

func TestHandleFilterKey_SpaceTypesASpace(t *testing.T) {
	app := &App{mode: viewFilter, filter: "GET"}
	app.handleFilterKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	assert.Equal(t, "GET ", app.filter)
}

func TestHandleFilterKey_ModifiedKeyTypesNothing(t *testing.T) {
	app := &App{mode: viewFilter, filter: "GET"}
	app.handleFilterKey(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	assert.Equal(t, "GET", app.filter)
}

func TestHandleFilterKey_CtrlCQuits(t *testing.T) {
	app := &App{mode: viewFilter, filter: "test"}

	_, cmd := app.handleFilterKey(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})

	require.NotNil(t, cmd, "ctrl+c must quit from the filter prompt like everywhere else")
	assert.IsType(t, tea.QuitMsg{}, cmd())
	assert.Equal(t, "test", app.filter, "the interrupt must not be typed into the filter")
}

func TestHandleConfirmKey_YConfirmsRestart(t *testing.T) {
	app := &App{mode: viewConfirmRestart}
	_, cmd := app.handleConfirmRestartKey(tea.KeyPressMsg{Code: 'y', Text: "y"})
	assert.Equal(t, viewList, app.mode)
	assert.Contains(t, app.status, "restarting")
	assert.NotNil(t, cmd, "y should trigger a restart command")
}

func TestHandleConfirmKey_YUpperConfirmsRestart(t *testing.T) {
	app := &App{mode: viewConfirmRestart}
	_, cmd := app.handleConfirmRestartKey(tea.KeyPressMsg{Code: 'Y', Text: "Y"})
	assert.Equal(t, viewList, app.mode)
	assert.Contains(t, app.status, "restarting")
	assert.NotNil(t, cmd)
}

func TestHandleConfirmKey_AnyOtherKeyCancels(t *testing.T) {
	app := &App{mode: viewConfirmRestart, status: "old"}
	app.handleConfirmRestartKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	assert.Equal(t, viewList, app.mode)
	assert.Empty(t, app.status, "canceling should clear status")
}

func TestHandleConfirmKey_EscCancels(t *testing.T) {
	app := &App{mode: viewConfirmRestart}
	app.handleConfirmRestartKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode)
}

func TestRenderConfirmOverlay_ContainsPrompt(t *testing.T) {
	overlay := renderConfirmOverlay("base content", 80, 24)
	assert.Contains(t, overlay, "Restart all workers?")
	assert.Contains(t, overlay, "[y]")
}

func TestHandleListKey_SlashEntersFilterMode(t *testing.T) {
	app := &App{mode: viewList, filter: "old"}
	app.handleListKey(tea.KeyPressMsg{Code: '/', Text: "/"})
	assert.Equal(t, viewFilter, app.mode)
	assert.Empty(t, app.filter, "/ should reset filter")
}

func TestHandleListKey_PTogglesPause(t *testing.T) {
	app := &App{mode: viewList}
	assert.False(t, app.paused)
	app.handleListKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
	assert.True(t, app.paused)
	app.handleListKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
	assert.False(t, app.paused)
}

func TestHandleListKey_RTriggersRestartOnFrankenPHP(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0}})
	app.mode = viewList
	app.handleListKey(tea.KeyPressMsg{Code: 'r', Text: "r"})
	assert.Equal(t, viewConfirmRestart, app.mode, "r should trigger confirm restart on FrankenPHP tab")
}

func TestHandleListKey_RNoOpOnCaddyTab(t *testing.T) {
	app := &App{
		mode:      viewList,
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy},
		tabStates: map[tab]*tabState{tabCaddy: {}},
	}
	app.handleListKey(tea.KeyPressMsg{Code: 'r', Text: "r"})
	assert.Equal(t, viewList, app.mode, "r should not trigger restart on Caddy tab")
}

func TestHandleListKey_SortCycling(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{{Index: 0}})
	app.sortBy = model.SortByIndex

	app.handleListKey(tea.KeyPressMsg{Code: 's', Text: "s"})
	assert.Equal(t, model.SortByState, app.sortBy, "s should advance sort field")

	app.handleListKey(tea.KeyPressMsg{Code: 'S', Text: "S"})
	assert.Equal(t, model.SortByIndex, app.sortBy, "S should reverse sort field")
}

func TestEnableFrankenPHP_NoDoubleAdd(t *testing.T) {
	app := &App{
		activeTab:     tabCaddy,
		tabs:          []tab{tabCaddy, tabFrankenPHP, tabConfig, tabCertificates},
		tabStates:     map[tab]*tabState{tabCaddy: {}, tabFrankenPHP: {}, tabConfig: {}, tabCertificates: {}},
		hasFrankenPHP: true,
		history:       newHistoryStore(),
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	})

	snap := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{
			ThreadDebugStates: []fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}},
		},
		Metrics:       fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
		HasFrankenPHP: true,
	}
	app.Update(fetchMsg{snap: snap})

	assert.Equal(t, []tab{tabCaddy, tabFrankenPHP, tabConfig, tabCertificates}, app.tabs, "should not duplicate FrankenPHP tab")
}

func TestEnableFrankenPHP_OnFetch_WithUpstreams(t *testing.T) {
	app := &App{
		activeTab:     tabCaddy,
		tabs:          []tab{tabCaddy, tabConfig, tabCertificates},
		tabStates:     map[tab]*tabState{tabCaddy: {}, tabConfig: {}, tabCertificates: {}},
		hasFrankenPHP: false,
		hasUpstreams:  false,
		history:       newHistoryStore(),
		downSince:     make(map[string]time.Time),
	}
	app.state.Update(&fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{Workers: map[string]*fetcher.WorkerMetrics{}},
	})

	snap := &fetcher.Snapshot{
		Threads: fetcher.ThreadsResponse{
			ThreadDebugStates: []fetcher.ThreadDebugState{{Index: 0, IsWaiting: true}},
		},
		Metrics: fetcher.MetricsSnapshot{
			Workers:   map[string]*fetcher.WorkerMetrics{},
			Upstreams: map[string]*fetcher.UpstreamMetrics{"backend": {}},
		},
		HasFrankenPHP: true,
	}
	app.Update(fetchMsg{snap: snap})

	assert.Equal(t, []tab{tabCaddy, tabFrankenPHP, tabUpstreams, tabConfig, tabCertificates}, app.tabs)
}

func TestEnableFrankenPHP_ThenUpstreams(t *testing.T) {
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy, tabConfig, tabCertificates},
		tabStates: map[tab]*tabState{tabCaddy: {}, tabConfig: {}, tabCertificates: {}},
	}

	app.enableFrankenPHP()
	app.enableUpstreams()

	assert.Equal(t, []tab{tabCaddy, tabFrankenPHP, tabUpstreams, tabConfig, tabCertificates}, app.tabs)
}

func TestEnableUpstreams_ThenFrankenPHP(t *testing.T) {
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy, tabConfig, tabCertificates},
		tabStates: map[tab]*tabState{tabCaddy: {}, tabConfig: {}, tabCertificates: {}},
	}

	app.enableUpstreams()
	app.enableFrankenPHP()

	assert.Equal(t, []tab{tabCaddy, tabFrankenPHP, tabUpstreams, tabConfig, tabCertificates}, app.tabs)
}

func TestConfigTab_SwitchViaTab(t *testing.T) {
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy, tabConfig},
		tabStates: map[tab]*tabState{tabCaddy: {}, tabConfig: {}},
	}

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, tabConfig, app.activeTab, "Tab should switch to config tab")
}

func TestConfigTab_SwitchViaNumber(t *testing.T) {
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy, tabConfig},
		tabStates: map[tab]*tabState{tabCaddy: {}, tabConfig: {}},
	}

	app.handleListKey(tea.KeyPressMsg{Code: '2', Text: "2"})
	assert.Equal(t, tabConfig, app.activeTab, "2 should switch to config tab")
}

func TestConfigTab_QQuits(t *testing.T) {
	app := &App{
		activeTab: tabConfig,
		tabs:      []tab{tabCaddy, tabConfig},
		tabStates: map[tab]*tabState{tabCaddy: {}, tabConfig: {}},
	}

	_, cmd := app.handleConfigListKey(tea.KeyPressMsg{Code: 'q', Text: "q"})
	assert.NotNil(t, cmd, "q in config tab should return a quit command")
}

func TestConfigTab_HelpToggle(t *testing.T) {
	app := &App{
		activeTab: tabConfig,
		tabs:      []tab{tabCaddy, tabConfig},
		tabStates: map[tab]*tabState{tabCaddy: {}, tabConfig: {}},
	}

	app.handleConfigListKey(tea.KeyPressMsg{Code: '?', Text: "?"})
	assert.Equal(t, viewHelp, app.mode, "pressing ? from config tab should switch to help")
}

func TestConfigFetchMsg_Error(t *testing.T) {
	app := &App{
		activeTab: tabConfig,
		tabs:      []tab{tabCaddy, tabConfig},
		tabStates: map[tab]*tabState{tabCaddy: {}, tabConfig: {}},
	}

	app.Update(configFetchMsg{err: fmt.Errorf("connection refused")})
	assert.Contains(t, app.status, "connection refused")
}

func TestConfigFetchMsg_OK(t *testing.T) {
	app := &App{
		activeTab: tabConfig,
		tabs:      []tab{tabCaddy, tabConfig},
		tabStates: map[tab]*tabState{tabCaddy: {}, tabConfig: {}},
	}

	raw := []byte(`{"apps":{"http":{}}}`)
	app.Update(configFetchMsg{raw: raw})
	assert.NotNil(t, app.configRoot, "configRoot should be populated")
	assert.True(t, app.configRoot.expanded, "root should be auto-expanded")
	assert.Equal(t, 0, app.configCursor)
}

func TestRPConfigFetchMsg_Error(t *testing.T) {
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy},
		tabStates: map[tab]*tabState{tabCaddy: {}},
	}

	app.Update(rpConfigFetchMsg{err: fmt.Errorf("connection refused")})
	assert.Contains(t, app.status, "upstream config fetch failed")
	assert.Contains(t, app.status, "connection refused")
	assert.Nil(t, app.rpConfigs, "rpConfigs should stay empty on error")
}

func TestRPConfigFetchMsg_OK(t *testing.T) {
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy},
		tabStates: map[tab]*tabState{tabCaddy: {}},
	}

	configs := []fetcher.ReverseProxyConfig{
		{LBPolicy: "round_robin"},
	}
	app.Update(rpConfigFetchMsg{configs: configs})
	assert.Equal(t, configs, app.rpConfigs)
	assert.Empty(t, app.status)
}

func TestUpdateDownSince(t *testing.T) {
	now := time.Now()
	app := &App{
		downSince: make(map[string]time.Time),
		viewTime:  now,
	}
	app.state.UpstreamDerived = []model.UpstreamDerived{
		{Address: "a:80", Healthy: true},
		{Address: "b:80", Healthy: false},
	}

	app.updateDownSince()
	assert.NotContains(t, app.downSince, "a:80", "healthy upstream should not be tracked")
	assert.Equal(t, now, app.downSince["b:80"], "down upstream should be tracked at viewTime")

	app.viewTime = now.Add(5 * time.Second)
	app.updateDownSince()
	assert.Equal(t, now, app.downSince["b:80"], "existing entry must not be reset while still down")

	app.state.UpstreamDerived[1].Healthy = true
	app.updateDownSince()
	assert.NotContains(t, app.downSince, "b:80", "recovered upstream should be cleared")
}

func TestUpdateDownSince_MultiHandlerSameAddress(t *testing.T) {
	now := time.Now()
	app := &App{
		downSince: make(map[string]time.Time),
		viewTime:  now,
	}
	app.state.UpstreamDerived = []model.UpstreamDerived{
		{Address: "a:80", Handler: "rp_0", Healthy: true},
		{Address: "a:80", Handler: "rp_1", Healthy: false},
	}

	app.updateDownSince()
	assert.NotContains(t, app.downSince, "a:80/rp_0", "healthy handler should not be tracked")
	assert.Equal(t, now, app.downSince["a:80/rp_1"], "only the down handler's key should be present")
}

func TestUpdateDownSince_PrunesMissingUpstreams(t *testing.T) {
	app := &App{
		downSince: map[string]time.Time{"old:80": time.Now().Add(-time.Minute)},
		viewTime:  time.Now(),
	}
	app.state.UpstreamDerived = []model.UpstreamDerived{
		{Address: "new:80", Healthy: true},
	}

	app.updateDownSince()
	assert.NotContains(t, app.downSince, "old:80", "removed upstream should be pruned")
}

func TestConfigTab_ThreeKey(t *testing.T) {
	app := &App{
		activeTab:     tabCaddy,
		tabs:          []tab{tabCaddy, tabConfig, tabFrankenPHP},
		tabStates:     map[tab]*tabState{tabCaddy: {}, tabConfig: {}, tabFrankenPHP: {}},
		hasFrankenPHP: true,
	}

	app.handleListKey(tea.KeyPressMsg{Code: '3', Text: "3"})
	assert.Equal(t, tabFrankenPHP, app.activeTab, "3 should switch to FrankenPHP tab")
}

func TestClampCursor_PluginTabResetsToZero(t *testing.T) {
	renderer := &stubPlugin{name: "myplugin"}
	cfg := Config{
		Plugins: []plugin.Plugin{renderer},
	}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)
	app.cursor = 42

	app.clampCursor()
	assert.Equal(t, 0, app.cursor, "plugin tab cursor should be clamped to 0")
}

func TestPluginTab_PgDownForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)
	app.height = 40

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyPgDown})
	assert.Equal(t, "pgdown", p.lastKey, "pgdown should be forwarded to the plugin")
}

func TestPluginTab_SlashForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: '/', Text: "/"})
	assert.Equal(t, viewList, app.mode, "filter should not activate on plugin tab")
	assert.Equal(t, "/", p.lastKey, "/ should be forwarded to the plugin")
}

func TestPluginTab_FilterWorksOnCaddy(t *testing.T) {
	app := NewApp(nil, Config{})

	app.handleListKey(tea.KeyPressMsg{Code: '/', Text: "/"})
	assert.Equal(t, viewFilter, app.mode, "filter should activate on Caddy tab")
}

func TestPluginFetchMsg_PreservesDataOnError(t *testing.T) {
	renderer := &stubPlugin{name: "myplugin"}
	cfg := Config{
		Plugins: []plugin.Plugin{renderer},
	}
	app := NewApp(nil, cfg)
	app.pluginGroups[0].data = "good-data"

	app.Update(pluginFetchMsg{groupIndex: 0, data: nil, err: assert.AnError})

	assert.Equal(t, "good-data", app.pluginGroups[0].data, "data should be preserved on error")
	assert.Equal(t, assert.AnError, app.pluginGroups[0].err)
}

func TestPluginFetchMsg_ClearsErrorOnSuccess(t *testing.T) {
	renderer := &stubPlugin{name: "myplugin"}
	cfg := Config{
		Plugins: []plugin.Plugin{renderer},
	}
	app := NewApp(nil, cfg)
	app.pluginGroups[0].err = assert.AnError

	app.Update(pluginFetchMsg{groupIndex: 0, data: "new-data", err: nil})

	assert.Equal(t, "new-data", app.pluginGroups[0].data)
	assert.NoError(t, app.pluginGroups[0].err, "error should be cleared on successful fetch")
}

func TestPluginFetchMsg_NilDataNilErrClearsError(t *testing.T) {
	renderer := &stubPlugin{name: "myplugin"}
	cfg := Config{
		Plugins: []plugin.Plugin{renderer},
	}
	app := NewApp(nil, cfg)
	app.pluginGroups[0].data = "old-data"
	app.pluginGroups[0].err = assert.AnError

	app.Update(pluginFetchMsg{groupIndex: 0, data: nil, err: nil})

	assert.Nil(t, app.pluginGroups[0].data, "data should be updated to nil on nil/nil fetch")
	assert.NoError(t, app.pluginGroups[0].err, "error should be cleared")
}

func TestAppClose(t *testing.T) {
	app := NewApp(nil, Config{})
	assert.NotPanics(t, func() {
		app.Close()
	})
}

type nilUpdatePlugin struct {
	stubPlugin
}

func (p *nilUpdatePlugin) Update(_ any, _, _ int) plugin.Renderer {
	return nil
}

type keyTrackingPlugin struct {
	stubPlugin
	lastKey string
}

func (p *keyTrackingPlugin) HandleKey(msg tea.KeyPressMsg) bool {
	p.lastKey = msg.String()
	return true
}

func (p *keyTrackingPlugin) Update(data any, _, _ int) plugin.Renderer {
	return p
}

func TestPluginTab_EnterForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, viewList, app.mode, "detail should not activate on plugin tab")
	assert.Equal(t, "enter", p.lastKey, "enter should be forwarded to the plugin")
}

func TestPluginTab_SKeyForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: 's', Text: "s"})
	assert.Equal(t, "s", p.lastKey, "s should be forwarded to the plugin")
}

func TestPluginTab_ShiftSKeyForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: 'S', Text: "S"})
	assert.Equal(t, "S", p.lastKey, "S should be forwarded to the plugin")
}

func TestPluginTab_RKeyForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: 'r', Text: "r"})
	assert.Equal(t, "r", p.lastKey, "r should be forwarded to the plugin")
}

func TestPluginTab_EnterStillOpensDetailOnCaddy(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.state.HostDerived = []model.HostDerived{{Host: "a.com"}}

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, viewDetail, app.mode, "enter should open detail on Caddy tab")
	assert.Empty(t, p.lastKey, "plugin should not receive enter on Caddy tab")
}

func TestPluginTab_RStillRestartsOnFrankenPHP(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}, HasFrankenPHP: true}
	app := NewApp(nil, cfg)
	app.switchTab(tabFrankenPHP)

	app.handleListKey(tea.KeyPressMsg{Code: 'r', Text: "r"})
	assert.Equal(t, viewConfirmRestart, app.mode, "r should trigger restart on FrankenPHP tab")
	assert.Empty(t, p.lastKey, "plugin should not receive r on FrankenPHP tab")
}

func TestPluginFetchMsg_OutOfRangeSetsStatus(t *testing.T) {
	renderer := &stubPlugin{name: "myplugin"}
	cfg := Config{Plugins: []plugin.Plugin{renderer}}
	app := NewApp(nil, cfg)

	app.Update(pluginFetchMsg{groupIndex: 5, data: "data", err: nil})
	assert.Contains(t, app.status, "unexpected index 5")
}

func TestPluginFetchMsg_NegativeIndexSetsStatus(t *testing.T) {
	app := NewApp(nil, Config{})

	app.Update(pluginFetchMsg{groupIndex: -1, data: "data", err: nil})
	assert.Contains(t, app.status, "unexpected index -1")
}

func TestPluginFetchMsg_NilUpdateReturnKeepsOldRenderer(t *testing.T) {
	p := &nilUpdatePlugin{stubPlugin: stubPlugin{name: "nilupdate"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)

	originalRenderer := app.pluginTabs[0].renderer
	app.Update(pluginFetchMsg{groupIndex: 0, data: "new-data", err: nil})

	assert.Equal(t, originalRenderer, app.pluginTabs[0].renderer, "renderer should not change when Update returns nil")
	assert.Equal(t, "new-data", app.pluginGroups[0].data, "data should still be updated even when Update returns nil")
	assert.NoError(t, app.pluginGroups[0].err, "no error should be set when Update returns nil")
}

func TestPluginFetchMsg_ClearsFetchingFlag(t *testing.T) {
	p := &stubPlugin{name: "test"}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.pluginGroups[0].fetching = true

	app.Update(pluginFetchMsg{groupIndex: 0, data: "data", err: nil})
	assert.False(t, app.pluginGroups[0].fetching, "fetching flag should be cleared after msg")
}

func TestPluginFetchMsg_ClearsFetchingFlagOnError(t *testing.T) {
	p := &stubPlugin{name: "test"}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.pluginGroups[0].fetching = true

	app.Update(pluginFetchMsg{groupIndex: 0, data: nil, err: assert.AnError})
	assert.False(t, app.pluginGroups[0].fetching, "fetching flag should be cleared even on error")
}

func TestPluginFetchMsg_UpdatePanicStillUpdatesData(t *testing.T) {
	p := &panicPlugin{stubPlugin: stubPlugin{name: "panicky"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.pluginGroups[0].data = "old-data"

	app.Update(pluginFetchMsg{groupIndex: 0, data: "new-data", err: nil})

	assert.Equal(t, "new-data", app.pluginGroups[0].data, "data should be updated even when Update panics")
	require.Error(t, app.pluginGroups[0].err, "error should be set from Update panic")
	assert.Contains(t, app.pluginGroups[0].err.Error(), "plugin panic during Update")
}

func TestPluginTab_UpKeyForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyUp})
	assert.Equal(t, "up", p.lastKey, "up should be forwarded to the plugin")
}

func TestPluginTab_DownKeyForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, "down", p.lastKey, "down should be forwarded to the plugin")
}

func TestPluginTab_HomeKeyForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyHome})
	assert.Equal(t, "home", p.lastKey, "home should be forwarded to the plugin")
}

func TestPluginTab_EndKeyForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyEnd})
	assert.Equal(t, "end", p.lastKey, "end should be forwarded to the plugin")
}

func TestPluginTab_PgUpForwardedToPlugin(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.switchTab(tabPluginBase)

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyPgUp})
	assert.Equal(t, "pgup", p.lastKey, "pgup should be forwarded to the plugin")
}

func TestPluginTab_NavKeysStillWorkOnCaddy(t *testing.T) {
	p := &keyTrackingPlugin{stubPlugin: stubPlugin{name: "track"}}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)
	app.cursor = 1

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyUp})
	assert.Equal(t, 0, app.cursor, "up should move cursor on Caddy tab")
	assert.Empty(t, p.lastKey, "plugin should not receive up on Caddy tab")
}

func TestEnableFrankenPHP_WithPlugins(t *testing.T) {
	p := &stubPlugin{name: "myplugin"}
	cfg := Config{Plugins: []plugin.Plugin{p}}
	app := NewApp(nil, cfg)

	assert.Equal(t, []tab{tabCaddy, tabLogs, tabConfig, tabCertificates, tabPluginBase}, app.tabs)

	app.enableFrankenPHP()

	assert.Equal(t, []tab{tabCaddy, tabFrankenPHP, tabLogs, tabConfig, tabCertificates, tabPluginBase}, app.tabs,
		"FrankenPHP should be inserted between Caddy and plugin tabs")
}
