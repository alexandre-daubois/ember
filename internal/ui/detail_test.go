package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alexandre-daubois/ember/internal/fetcher"
	"github.com/alexandre-daubois/ember/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		input int64
		want  string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1 KB"},
		{1048576, "1 MB"},
		{10485760, "10 MB"},
		{536870912, "512 MB"},
	}

	for _, tt := range tests {
		got := formatBytes(tt.input)
		assert.Equal(t, tt.want, got, "formatBytes(%d)", tt.input)
	}
}

func TestTruncateURI(t *testing.T) {
	assert.Equal(t, "/short", truncateURI("/short", 20))
	assert.Equal(t, "/api/v1/very/long…", truncateURI("/api/v1/very/long/path/here", 18))
	assert.Equal(t, "/a…", truncateURI("/abcdef", 3))
	assert.Empty(t, truncateURI("/abcdef", 0))
	// Wide runes count as two cells and are never split mid-rune.
	assert.Equal(t, "/世世世世…", truncateURI("/"+strings.Repeat("世", 20), 10),
		"truncation must be cell-aware and rune-safe")
}

func TestRenderDetailPanel_ContainsThreadInfo(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index:         5,
		Name:          "Worker PHP Thread - /app/worker.php",
		IsBusy:        true,
		CurrentMethod: "POST",
		CurrentURI:    "/api/users",
		MemoryUsage:   10 * 1024 * 1024,
		RequestCount:  1234,
	}
	panel := renderDetailPanel(thread, 44, 25, nil, time.Now())

	assert.Contains(t, panel, "Thread #5")
	assert.Contains(t, panel, "POST")
	assert.Contains(t, panel, "/api/users")
	assert.Contains(t, panel, "10 MB")
	assert.Contains(t, panel, "1,234")
	assert.Contains(t, panel, "BUSY")
}

// panelContentLines returns the 1-based index of the last non-empty content
// line, ignoring box borders and trailing padding.
func panelContentLines(panel string) int {
	last := 0
	for i, l := range strings.Split(panel, "\n") {
		if strings.TrimSpace(strings.Trim(l, "│╭╮╰╯─ ")) != "" {
			last = i + 1
		}
	}
	return last
}

func TestRenderDetailPanel_LongURIDoesNotWrap(t *testing.T) {
	base := fetcher.ThreadDebugState{
		Index: 1, Name: "Thread 1", IsBusy: true,
		CurrentMethod:    "GET",
		CurrentURI:       "/x",
		RequestStartedAt: time.Now().Add(-time.Second).UnixMilli(),
		MemoryUsage:      5 << 20,
		RequestCount:     10,
	}
	long := base
	long.CurrentURI = "/" + strings.Repeat("a", 200)

	const width, height = 44, 100
	shortLines := panelContentLines(renderDetailPanel(base, width, height, nil, time.Now()))
	longLines := panelContentLines(renderDetailPanel(long, width, height, nil, time.Now()))

	assert.Equal(t, shortLines, longLines,
		"a long URI must be truncated to fit one line, not wrap and grow the panel by a line")
}

func TestRenderDetailPanel_WideRuneURINoMojibake(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index: 1, IsBusy: true, CurrentMethod: "GET",
		CurrentURI: "/" + strings.Repeat("世", 80),
	}
	panel := renderDetailPanel(thread, 44, 40, nil, time.Now())
	assert.NotContains(t, panel, "�", "URI must be truncated on a rune boundary, not mid-byte")
}

func TestRenderHostDetailPanel_WideRuneHostNoMojibake(t *testing.T) {
	panel := renderHostDetailPanel(model.HostDerived{Host: strings.Repeat("世", 80)}, 44, 30)
	assert.NotContains(t, panel, "�", "host title must be truncated on a rune boundary, not mid-byte")
}

func TestRenderDetailPanel_IdleThread(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index:                    2,
		Name:                     "Regular PHP Thread",
		IsWaiting:                true,
		WaitingSinceMilliseconds: 5000,
	}
	panel := renderDetailPanel(thread, 44, 25, nil, time.Now())

	assert.Contains(t, panel, "Thread #2")
	assert.Contains(t, panel, "IDLE")
	assert.Contains(t, panel, "5000ms")
}

func TestRenderDetailPanel_NameTruncation(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index: 0,
		Name:  strings.Repeat("A", 100),
	}
	panel := renderDetailPanel(thread, 30, 15, nil, time.Now())

	assert.Contains(t, panel, "…")
}

func TestRenderDetailPanel_WorkerScript(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index:  3,
		Name:   "Worker PHP Thread - /app/worker.php",
		IsBusy: true,
	}
	panel := renderDetailPanel(thread, 44, 25, nil, time.Now())

	assert.Contains(t, panel, "Thread #3")
	assert.Contains(t, panel, "worker")
	assert.Contains(t, panel, "/app/worker.php")
}

func TestRenderDetailPanel_SectionHeaders(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index:         1,
		Name:          "Thread",
		IsBusy:        true,
		CurrentMethod: "GET",
		CurrentURI:    "/test",
		MemoryUsage:   5 * 1024 * 1024,
		RequestCount:  42,
	}
	panel := renderDetailPanel(thread, 44, 25, nil, time.Now())

	assert.Contains(t, panel, "Request")
	assert.Contains(t, panel, "Resources")
}

func TestRenderDetailPanel_Memory(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index:       1,
		Name:        "Thread",
		IsWaiting:   true,
		MemoryUsage: 5 * 1024 * 1024,
	}
	panel := renderDetailPanel(thread, 44, 25, nil, time.Now())

	assert.Contains(t, panel, "5 MB")
}

func TestDetailPanel_SideLayout(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Thread 0", IsWaiting: true},
		{Index: 1, Name: "Thread 1", IsBusy: true},
	})
	app.mode = viewDetail
	app.width = 130
	app.height = 30

	view := app.View().Content
	require.NotEmpty(t, view)

	assert.Contains(t, view, "Thread #0")
}

func TestDetailPanel_BottomLayout(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Thread 0", IsWaiting: true},
		{Index: 1, Name: "Thread 1", IsBusy: true},
	})
	app.mode = viewDetail
	app.width = 70
	app.height = 30

	view := app.View().Content
	require.NotEmpty(t, view)

	assert.Contains(t, view, "Thread #0")
}

func TestDetailPanel_NavigateWithUpDown(t *testing.T) {
	app := newAppWithThreads([]fetcher.ThreadDebugState{
		{Index: 0, Name: "Thread 0"},
		{Index: 1, Name: "Thread 1"},
		{Index: 2, Name: "Thread 2"},
	})
	app.mode = viewDetail
	app.cursor = 0

	app.handleDetailKey(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, 1, app.cursor)

	app.handleDetailKey(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, 2, app.cursor)

	app.handleDetailKey(tea.KeyPressMsg{Code: tea.KeyUp})
	assert.Equal(t, 1, app.cursor)
}

func TestDetailPanel_EscClosesPanel(t *testing.T) {
	app := &App{
		mode: viewDetail,
	}

	app.handleDetailKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, viewList, app.mode)
}

func TestDetailPanel_CtrlCQuits(t *testing.T) {
	app := &App{
		mode: viewDetail,
	}

	_, cmd := app.handleDetailKey(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})

	require.NotNil(t, cmd, "ctrl+c must quit from the detail view like everywhere else")
	assert.IsType(t, tea.QuitMsg{}, cmd())
	assert.Equal(t, viewDetail, app.mode, "quitting must not silently fall back to the list")
}

func TestRenderStateBadge(t *testing.T) {
	busy := renderStateBadge(fetcher.ThreadDebugState{IsBusy: true})
	assert.Contains(t, busy, "BUSY")

	idle := renderStateBadge(fetcher.ThreadDebugState{IsWaiting: true})
	assert.Contains(t, idle, "IDLE")

	other := renderStateBadge(fetcher.ThreadDebugState{State: "starting"})
	assert.Contains(t, other, "STARTING")
}

func TestFormatDuration(t *testing.T) {
	assert.Equal(t, "500ms", formatDuration(500*1e6))
	assert.Equal(t, "1500ms", formatDuration(1500*1e6))
	assert.Equal(t, "10.0s", formatDuration(10000*1e6))
	assert.Equal(t, "2.0m", formatDuration(120*1e9))
	assert.Equal(t, "1.0h", formatDuration(time.Hour))
	assert.Equal(t, "1.0d", formatDuration(24*time.Hour))
	assert.Equal(t, "0ms", formatDuration(0))
	assert.Equal(t, "9000ms", formatDuration(9*time.Second))
}

func TestRenderMemSparkline_Empty(t *testing.T) {
	assert.Empty(t, renderMemSparkline(nil, 10))
	assert.Empty(t, renderMemSparkline([]int64{100}, 10))
}

func TestRenderMemSparkline_Trend(t *testing.T) {
	samples := []int64{100, 200, 300, 400, 500}
	result := renderMemSparkline(samples, 10)
	assert.NotEmpty(t, result)
}

func TestRenderDetailPanel_MemorySparkline(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index:       1,
		Name:        "Thread",
		IsWaiting:   true,
		MemoryUsage: 10 * 1024 * 1024,
	}
	samples := []int64{5 * 1024 * 1024, 6 * 1024 * 1024, 8 * 1024 * 1024, 10 * 1024 * 1024}
	panel := renderDetailPanel(thread, 44, 25, samples, time.Now())

	assert.Contains(t, panel, "10 MB")
	plain := stripANSI(panel)
	for _, block := range []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"} {
		if strings.Contains(plain, block) {
			return
		}
	}
	t.Error("expected sparkline blocks in detail panel")
}

func TestRenderDetailPanel_NoSparklineWithoutSamples(t *testing.T) {
	thread := fetcher.ThreadDebugState{
		Index:       1,
		Name:        "Thread",
		IsWaiting:   true,
		MemoryUsage: 10 * 1024 * 1024,
	}
	panel := renderDetailPanel(thread, 44, 25, nil, time.Now())
	plain := stripANSI(panel)
	for _, block := range []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇"} {
		assert.NotContains(t, plain, block, "should not have sparkline blocks without samples")
	}
}

func TestRenderHostDetailPanel_BasicInfo(t *testing.T) {
	h := model.HostDerived{
		Host:          "api.example.com",
		RPS:           42.5,
		InFlight:      3,
		AvgTime:       12.5,
		TotalRequests: 5000,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "api.example.com")
	assert.Contains(t, panel, "Traffic")
	assert.Contains(t, panel, "42/s")
	assert.Contains(t, panel, "5,000")
	assert.Contains(t, panel, "Latency")
	assert.Contains(t, panel, "12.5ms")
}

func TestRenderHostDetailPanel_WithPercentiles(t *testing.T) {
	h := model.HostDerived{
		Host:           "test.com",
		HasPercentiles: true,
		P50:            5.0,
		P90:            15.0,
		P95:            25.0,
		P99:            50.0,
		AvgTime:        10.0,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "P50")
	assert.Contains(t, panel, "5.0ms")
	assert.Contains(t, panel, "P90")
	assert.Contains(t, panel, "15.0ms")
	assert.Contains(t, panel, "P95")
	assert.Contains(t, panel, "25.0ms")
	assert.Contains(t, panel, "P99")
	assert.Contains(t, panel, "50.0ms")
}

func TestRenderHostDetailPanel_NoPercentiles(t *testing.T) {
	h := model.HostDerived{
		Host:           "test.com",
		HasPercentiles: false,
		AvgTime:        0,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "Latency")
	assert.Contains(t, panel, "—")
}

func TestRenderHostDetailPanel_StatusCodes(t *testing.T) {
	h := model.HostDerived{
		Host: "test.com",
		StatusCodes: map[int]float64{
			200: 40.0,
			301: 5.0,
			404: 2.5,
			500: 0.5,
		},
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "Status Codes")
	assert.Contains(t, panel, "200")
	assert.Contains(t, panel, "301")
	assert.Contains(t, panel, "404")
	assert.Contains(t, panel, "500")
}

func TestRenderHostDetailPanel_Methods(t *testing.T) {
	h := model.HostDerived{
		Host:        "test.com",
		MethodRates: map[string]float64{"GET": 40.0, "POST": 10.0},
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "Methods")
	assert.Contains(t, panel, "GET")
	assert.Contains(t, panel, "POST")
	assert.Contains(t, panel, "80%")
	assert.Contains(t, panel, "20%")
}

func TestRenderHostDetailPanel_ResponseSize(t *testing.T) {
	h := model.HostDerived{
		Host:            "test.com",
		AvgResponseSize: 4096,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "Transfer Size")
	assert.Contains(t, panel, "Resp avg")
	assert.Contains(t, panel, "4 KB")
}

func TestRenderHostDetailPanel_ErrorRate(t *testing.T) {
	h := model.HostDerived{
		Host:      "test.com",
		ErrorRate: 7.5,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "Errors")
	assert.Contains(t, panel, "7.5/s")
}

func TestRenderHostDetailPanel_NoErrorRateWhenZero(t *testing.T) {
	h := model.HostDerived{
		Host:      "test.com",
		ErrorRate: 0,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.NotContains(t, panel, "Errors")
}

func TestRenderHostDetailPanel_TTFB(t *testing.T) {
	h := model.HostDerived{
		Host:    "test.com",
		HasTTFB: true,
		TTFBP50: 2.0,
		TTFBP90: 8.0,
		TTFBP95: 15.0,
		TTFBP99: 40.0,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "TTFB")
	assert.Contains(t, panel, "2.0ms")
	assert.Contains(t, panel, "8.0ms")
	assert.Contains(t, panel, "15.0ms")
	assert.Contains(t, panel, "40.0ms")
}

func TestRenderHostDetailPanel_NoTTFBWhenDisabled(t *testing.T) {
	h := model.HostDerived{
		Host:    "test.com",
		HasTTFB: false,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.NotContains(t, panel, "TTFB")
}

func TestRenderHostDetailPanel_RequestSize(t *testing.T) {
	h := model.HostDerived{
		Host:           "test.com",
		AvgRequestSize: 8192,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "Transfer Size")
	assert.Contains(t, panel, "Req avg")
	assert.Contains(t, panel, "8 KB")
}

func TestRenderHostDetailPanel_BothRequestAndResponseSize(t *testing.T) {
	h := model.HostDerived{
		Host:            "test.com",
		AvgRequestSize:  2048,
		AvgResponseSize: 4096,
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "Transfer Size")
	assert.Contains(t, panel, "Req avg")
	assert.Contains(t, panel, "2 KB")
	assert.Contains(t, panel, "Resp avg")
	assert.Contains(t, panel, "4 KB")
}

func TestRenderHostDetailPanel_StarHost(t *testing.T) {
	h := model.HostDerived{
		Host: "*",
	}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "* (All traffic)")
}

func TestRenderHostDetailPanel_Footer(t *testing.T) {
	h := model.HostDerived{Host: "test.com"}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, panel, "Esc")
	assert.Contains(t, panel, "close")
}

func TestRenderHostDetailPanel_Breadcrumb(t *testing.T) {
	h := model.HostDerived{Host: "api.example.com"}
	panel := renderHostDetailPanel(h, 44, 30)

	assert.Contains(t, stripANSI(panel), "Caddy › api.example.com")
}

func TestRenderDetailPanel_Breadcrumb(t *testing.T) {
	thread := fetcher.ThreadDebugState{Index: 7, Name: "Thread", IsWaiting: true}
	panel := renderDetailPanel(thread, 44, 25, nil, time.Now())

	assert.Contains(t, stripANSI(panel), "FrankenPHP › Thread #7")
}

func TestHostDetailPanel_SideLayout(t *testing.T) {
	app := newAppWithHosts([]model.HostDerived{
		{Host: "example.com", RPS: 10, StatusCodes: map[int]float64{200: 10}},
		{Host: "api.com", RPS: 5, StatusCodes: map[int]float64{200: 5}},
	})
	app.mode = viewDetail
	app.width = 130
	app.height = 30

	view := app.View().Content
	require.NotEmpty(t, view)
	assert.Contains(t, view, "example.com")
	assert.Contains(t, view, "Traffic")
}

func TestHostDetailPanel_BottomLayout(t *testing.T) {
	app := newAppWithHosts([]model.HostDerived{
		{Host: "example.com", RPS: 10, StatusCodes: map[int]float64{200: 10}},
	})
	app.mode = viewDetail
	app.width = 70
	app.height = 30

	view := app.View().Content
	require.NotEmpty(t, view)
	assert.Contains(t, view, "example.com")
}

func TestHostDetailPanel_EnterOpensDetail(t *testing.T) {
	app := newAppWithHosts([]model.HostDerived{
		{Host: "example.com", StatusCodes: map[int]float64{}},
	})
	app.mode = viewList

	app.handleListKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, viewDetail, app.mode)
}

func TestHostDetailPanel_RestartNotAvailable(t *testing.T) {
	app := newAppWithHosts([]model.HostDerived{
		{Host: "example.com", StatusCodes: map[int]float64{}},
	})
	app.mode = viewDetail

	app.handleDetailKey(tea.KeyPressMsg{Code: 'r', Text: "r"})
	assert.Equal(t, viewDetail, app.mode, "r should not trigger restart on Caddy tab")
}

func TestSectionHeader_FillsWidth(t *testing.T) {
	raw := sectionHeader("Request", 40)
	plain := stripANSI(raw)
	assert.Len(t, []rune(plain), 40, "section header should fill the target width in runes")
}

func TestSectionHeader_NarrowWidth(t *testing.T) {
	raw := sectionHeader("Request", 5)
	plain := stripANSI(raw)
	assert.NotEmpty(t, plain, "narrow section header should still produce output")
	assert.LessOrEqual(t, len([]rune(plain)), 14, "should not exceed prefix + label length")
}

func TestRenderWaterfall_TwoPhases(t *testing.T) {
	h := model.HostDerived{
		HasPercentiles: true,
		HasTTFB:        true,
		P50:            100,
		TTFBP50:        60,
	}
	lines := renderWaterfall(h, 40)

	require.NotNil(t, lines)
	joined := strings.Join(lines, "\n")
	assert.Contains(t, joined, "TTFB")
	assert.Contains(t, joined, "Xfer")
	assert.Contains(t, joined, "■")
}

func TestRenderWaterfall_BarNeverExceedsWidth(t *testing.T) {
	h := model.HostDerived{
		HasPercentiles: true,
		HasTTFB:        true,
		P50:            50,
		TTFBP50:        80,
	}
	lines := renderWaterfall(h, 40)
	require.NotNil(t, lines)
	barLine := stripANSI(lines[0])
	runeCount := len([]rune(barLine))
	assert.LessOrEqual(t, runeCount, 40+4, "bar with brackets and padding should not exceed barWidth + chrome")
}

func TestRenderWaterfall_NilWhenTooNarrow(t *testing.T) {
	h := model.HostDerived{
		HasPercentiles: true,
		HasTTFB:        true,
		P50:            100,
		TTFBP50:        60,
	}
	assert.Nil(t, renderWaterfall(h, 0))
	assert.Nil(t, renderWaterfall(h, -5))
}

func TestRenderWaterfall_NilWhenNoTTFB(t *testing.T) {
	h := model.HostDerived{
		HasPercentiles: true,
		HasTTFB:        false,
		P50:            100,
	}
	assert.Nil(t, renderWaterfall(h, 40))
}

func TestRenderWaterfall_NilWhenNoPercentiles(t *testing.T) {
	h := model.HostDerived{
		HasPercentiles: false,
		HasTTFB:        true,
		TTFBP50:        60,
	}
	assert.Nil(t, renderWaterfall(h, 40))
}

func TestRenderWaterfall_TTFBClampedToTotal(t *testing.T) {
	h := model.HostDerived{
		HasPercentiles: true,
		HasTTFB:        true,
		P50:            50,
		TTFBP50:        80,
	}
	lines := renderWaterfall(h, 40)

	require.NotNil(t, lines)
	legend := lines[1]
	assert.Contains(t, legend, "TTFB 50.0ms")
	assert.Contains(t, legend, "Xfer 0.0ms")
}

func TestRenderHostDetailPanel_IncludesWaterfall(t *testing.T) {
	h := model.HostDerived{
		Host:           "test.com",
		HasPercentiles: true,
		HasTTFB:        true,
		P50:            100,
		TTFBP50:        60,
	}
	panel := renderHostDetailPanel(h, 60, 40)

	assert.Contains(t, panel, "Waterfall")
}

func TestRenderHostDetailPanel_NoWaterfallWithoutTTFB(t *testing.T) {
	h := model.HostDerived{
		Host:           "test.com",
		HasPercentiles: true,
		HasTTFB:        false,
		P50:            100,
	}
	panel := renderHostDetailPanel(h, 60, 40)

	assert.NotContains(t, panel, "Waterfall")
}

func newAppWithHosts(hosts []model.HostDerived) *App {
	hostMetrics := make(map[string]*fetcher.HostMetrics)
	for _, h := range hosts {
		hostMetrics[h.Host] = &fetcher.HostMetrics{
			Host:        h.Host,
			StatusCodes: make(map[int]float64),
			Methods:     make(map[string]float64),
		}
	}
	snap := &fetcher.Snapshot{
		Metrics: fetcher.MetricsSnapshot{
			Workers:        map[string]*fetcher.WorkerMetrics{},
			Hosts:          hostMetrics,
			HasHTTPMetrics: true,
		},
	}
	app := &App{
		activeTab: tabCaddy,
		tabs:      []tab{tabCaddy},
		tabStates: map[tab]*tabState{tabCaddy: {}},
		width:     120,
		height:    30,
		history:   newHistoryStore(),
	}
	app.state.Update(snap)
	app.state.HostDerived = hosts
	return app
}

// Pins the rendered width of bordered blocks to the width they are given, borders included.
func TestBorderedPanels_RenderAtRequestedWidth(t *testing.T) {
	thread := fetcher.ThreadDebugState{Index: 1, IsBusy: true, CurrentURI: "/x"}
	cases := []struct {
		name  string
		out   string
		width int
	}{
		{"thread detail", renderDetailPanel(thread, 44, 30, nil, time.Now()), 44},
		{"host detail", renderHostDetailPanel(model.HostDerived{Host: "example.com"}, 44, 30), 44},
		{"logs sidepanel", renderSidepanel(nil, 0, false, 20, 10), 20},
		{"logs sidepanel below its minimum", renderSidepanel(nil, 0, false, 3, 10), 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.width, lipgloss.Width(tc.out))
		})
	}
}
