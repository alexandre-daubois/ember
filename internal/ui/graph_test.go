package ui

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var colourSGR = regexp.MustCompile(`\x1b\[(?:[0-9:]*;)*(?:3[0-8]|4[0-8]|9[0-7]|10[0-7])(?:[;:][0-9:;]*)?m`)

type staticView string

func (s staticView) Init() tea.Cmd                       { return tea.Quit }
func (s staticView) Update(tea.Msg) (tea.Model, tea.Cmd) { return s, nil }
func (s staticView) View() tea.View                      { return tea.NewView(string(s)) }

func runGraphProgram(t *testing.T, profile colorprofile.Profile) string {
	t.Helper()
	data := []float64{1, 5, 3, 8, 2, 6, 4}
	var out bytes.Buffer
	p := tea.NewProgram(staticView(renderGraphPanels(120, 50, data, data, data, data, data, true)),
		tea.WithInput(nil), tea.WithOutput(&out), tea.WithColorProfile(profile), tea.WithWindowSize(120, 50))
	_, err := p.Run()
	require.NoError(t, err)
	return out.String()
}

func TestRenderGraphPanels_ASCIIProfileEmitsNoColour(t *testing.T) {
	out := runGraphProgram(t, colorprofile.ASCII)
	assert.Contains(t, out, "CPU")
	assert.NotRegexp(t, colourSGR, out, "NO_COLOR must emit no colour, including asciigraph's own series colours")
}

func TestRenderGraphPanels_TrueColorProfileEmitsColour(t *testing.T) {
	assert.Regexp(t, colourSGR, runGraphProgram(t, colorprofile.TrueColor))
}

func TestRenderGraphPanels_FitsWithinHeight(t *testing.T) {
	data := []float64{1, 5, 3, 8, 2, 6, 4}
	cases := []struct {
		name          string
		height        int
		hasFrankenPHP bool
	}{
		{"80x24 with frankenphp", 24, true},
		{"80x24 without frankenphp", 24, false},
		{"tall terminal", 50, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := renderGraphPanels(80, tc.height, data, data, data, data, data, tc.hasFrankenPHP)
			lines := strings.Count(out, "\n") + 1
			assert.LessOrEqual(t, lines, tc.height,
				"graph panels must fit within the requested height, not overflow and get truncated")
		})
	}
}

func TestRenderGraphPanels_AllEmpty(t *testing.T) {
	out := renderGraphPanels(80, 40, nil, nil, nil, nil, nil, true)
	assert.Contains(t, out, "no data")
}

func TestRenderGraphPanels_ContainsAllPanelTitles(t *testing.T) {
	data := []float64{1, 2, 3, 4, 5}
	out := renderGraphPanels(120, 50, data, data, data, data, data, true)
	for _, title := range []string{"CPU", "RPS", "RSS", "Queue", "Busy Threads"} {
		assert.Contains(t, out, title, "should contain panel %q", title)
	}
}

func TestRenderGraphPanels_WithoutFrankenPHP(t *testing.T) {
	data := []float64{1, 2, 3, 4, 5}
	out := renderGraphPanels(120, 50, data, data, data, data, data, false)
	assert.Contains(t, out, "CPU")
	assert.Contains(t, out, "RPS")
	assert.Contains(t, out, "RSS")
	assert.NotContains(t, out, "Queue")
	assert.NotContains(t, out, "Busy Threads")
}

func TestRenderGraphPanels_NarrowTerminal(t *testing.T) {
	data := []float64{1, 2, 3}
	out := renderGraphPanels(30, 20, data, data, data, data, data, true)
	assert.NotEmpty(t, out)
	assert.Contains(t, out, "CPU")
}

func TestRenderGraphPanels_ShortTerminal(t *testing.T) {
	data := []float64{1, 2, 3}
	out := renderGraphPanels(80, 10, data, data, data, data, data, true)
	assert.NotEmpty(t, out)
	assert.Contains(t, out, "CPU")
}

func TestRenderSingleGraph_NoData(t *testing.T) {
	p := graphPanel{title: "Test", unit: "%", values: nil}
	out := renderSingleGraph(p, 40, graphPanelHeight)
	assert.Contains(t, out, "no data")
	assert.Contains(t, out, "Test")
}

func TestRenderSingleGraph_WithUnit(t *testing.T) {
	p := graphPanel{title: "CPU", unit: "%", values: []float64{10, 20, 30}}
	out := renderSingleGraph(p, 40, graphPanelHeight)
	assert.Contains(t, out, "CPU")
	assert.Contains(t, out, "30.0 %")
}

func TestRenderSingleGraph_WithoutUnit(t *testing.T) {
	p := graphPanel{title: "Queue", unit: "", values: []float64{0, 1, 2}}
	out := renderSingleGraph(p, 40, graphPanelHeight)
	assert.Contains(t, out, "Queue")
	assert.Contains(t, out, "2")
}

func TestRenderSingleGraph_AllZeros(t *testing.T) {
	p := graphPanel{title: "Queue", unit: "", values: []float64{0, 0, 0, 0, 0}}
	out := renderSingleGraph(p, 60, graphPanelHeight)
	lines := strings.Split(out, "\n")
	// header line + margin + graphPanelHeight chart lines
	assert.GreaterOrEqual(t, len(lines), graphPanelHeight, "graph should use full height even with all zeros")
}

func TestRenderSingleGraph_TruncatesDataToWidth(t *testing.T) {
	values := make([]float64, 500)
	for i := range values {
		values[i] = float64(i)
	}
	p := graphPanel{title: "Big", unit: "", values: values}
	out := renderSingleGraph(p, 40, graphPanelHeight)
	assert.Contains(t, out, "Big")
	assert.NotEmpty(t, out)
}

func TestRenderSingleGraph_NarrowWidth(t *testing.T) {
	p := graphPanel{title: "CPU", unit: "%", values: []float64{1, 2, 3}}
	out := renderSingleGraph(p, 15, graphPanelHeight)
	assert.Contains(t, out, "CPU")
	assert.NotEmpty(t, out)
}

func TestRenderSingleGraph_SingleValue(t *testing.T) {
	p := graphPanel{title: "RPS", unit: "req/s", values: []float64{42}}
	out := renderSingleGraph(p, 40, graphPanelHeight)
	assert.Contains(t, out, "42.0 req/s")
}

func TestRenderSingleGraph_FloatPrecisionStability(t *testing.T) {
	valuesAbove := []float64{0.5, 0.8, 1.00000095367}
	valuesExact := []float64{0.5, 0.8, 1.0}

	p1 := graphPanel{title: "RSS", unit: "MB", values: valuesAbove, color: 0}
	p2 := graphPanel{title: "RSS", unit: "MB", values: valuesExact, color: 0}

	out1 := renderSingleGraph(p1, 60, graphPanelHeight)
	out2 := renderSingleGraph(p2, 60, graphPanelHeight)

	lines1 := strings.Split(out1, "\n")
	lines2 := strings.Split(out2, "\n")
	assert.Len(t, lines2, len(lines1), "same height regardless of float precision noise")
}

func TestRenderSingleGraph_DoesNotMutateOriginal(t *testing.T) {
	original := []float64{0.1234567, 0.9999999, 1.00000095}
	snapshot := make([]float64, len(original))
	copy(snapshot, original)

	p := graphPanel{title: "Test", unit: "%", values: original}
	renderSingleGraph(p, 60, graphPanelHeight)

	assert.Equal(t, snapshot, original, "original slice must not be modified")
}
