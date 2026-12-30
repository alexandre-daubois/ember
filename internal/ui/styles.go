package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// hasDarkBackground stays true until the terminal answers the background
// colour query that Init sends.
var hasDarkBackground = true

// adaptiveColor resolves on every render, so the styles below follow
// hasDarkBackground once the terminal has answered.
type adaptiveColor struct{ light, dark color.Color }

func (c adaptiveColor) RGBA() (r, g, b, a uint32) {
	if hasDarkBackground {
		return c.dark.RGBA()
	}
	return c.light.RGBA()
}

var (
	subtle     = adaptiveColor{light: lipgloss.Color("#7A6652"), dark: lipgloss.Color("#A0896E")}
	amber      = adaptiveColor{light: lipgloss.Color("#CC8800"), dark: lipgloss.Color("#FFAA00")}
	ember      = adaptiveColor{light: lipgloss.Color("#CC4400"), dark: lipgloss.Color("#FF6B35")}
	red        = adaptiveColor{light: lipgloss.Color("#CC0000"), dark: lipgloss.Color("#FF4444")}
	warn       = adaptiveColor{light: lipgloss.Color("#CC6600"), dark: lipgloss.Color("#FF8C00")}
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ember)

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ember).
			Padding(0, 1)

	tableHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(subtle).
				BorderBottom(true).
				BorderStyle(lipgloss.NormalBorder()).
				BorderForeground(subtle)

	selectedRowStyle = lipgloss.NewStyle().
				Reverse(true)

	busyStyle    = lipgloss.NewStyle().Foreground(red)
	idleStyle    = lipgloss.NewStyle().Foreground(amber)
	greyStyle    = lipgloss.NewStyle().Foreground(subtle)
	warnStyle    = lipgloss.NewStyle().Foreground(warn)
	dangerStyle  = lipgloss.NewStyle().Bold(true).Foreground(red)
	helpStyle    = lipgloss.NewStyle().Foreground(subtle)
	helpKeyStyle = lipgloss.NewStyle().Foreground(ember).Bold(true)

	separatorStyle = lipgloss.NewStyle().Foreground(subtle)

	green   = adaptiveColor{light: lipgloss.Color("#228B22"), dark: lipgloss.Color("#44CC44")}
	okStyle = lipgloss.NewStyle().Foreground(green)
)
