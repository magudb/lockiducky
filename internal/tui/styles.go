package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
)

var (
	// Color palette
	primaryColor    = lipgloss.Color("#3b82f6") // Blue
	secondaryColor  = lipgloss.Color("#10b981") // Green
	dangerColor     = lipgloss.Color("#ef4444") // Red
	warningColor    = lipgloss.Color("#f59e0b") // Yellow
	mutedColor      = lipgloss.Color("#6b7280") // Gray
	backgroundColor = lipgloss.Color("#1f2937") // Dark gray
	surfaceColor    = lipgloss.Color("#374151") // Lighter gray
	textColor       = lipgloss.Color("#f9fafb") // White

	// Base styles
	baseStyle = lipgloss.NewStyle().
			Foreground(textColor)

	// Header styles
	titleStyle = lipgloss.NewStyle().
			Foreground(primaryColor).
			Bold(true).
			Padding(1, 2).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(primaryColor)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(mutedColor).
			Italic(true)

	// Container styles
	containerStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(surfaceColor).
			Padding(1, 2).
			Margin(1, 0)

	focusedContainerStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(primaryColor).
				Padding(1, 2).
				Margin(1, 0)

	// Button styles
	buttonStyle = lipgloss.NewStyle().
			Background(primaryColor).
			Foreground(textColor).
			Padding(0, 2).
			Margin(0, 1).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(primaryColor)

	focusedButtonStyle = lipgloss.NewStyle().
				Background(secondaryColor).
				Foreground(textColor).
				Padding(0, 2).
				Margin(0, 1).
				Border(lipgloss.RoundedBorder()).
				BorderForeground(secondaryColor).
				Bold(true)

	dangerButtonStyle = lipgloss.NewStyle().
				Background(dangerColor).
				Foreground(textColor).
				Padding(0, 2).
				Margin(0, 1).
				Border(lipgloss.RoundedBorder()).
				BorderForeground(dangerColor)

	// List styles
	listItemStyle = lipgloss.NewStyle().
			Padding(0, 2)

	selectedListItemStyle = lipgloss.NewStyle().
				Background(primaryColor).
				Foreground(textColor).
				Padding(0, 2).
				Bold(true)

	// Status styles
	statusConnectedStyle = lipgloss.NewStyle().
				Foreground(secondaryColor).
				Bold(true)

	statusDisconnectedStyle = lipgloss.NewStyle().
				Foreground(dangerColor).
				Bold(true)

	statusWarningStyle = lipgloss.NewStyle().
				Foreground(warningColor).
				Bold(true)

	// Input styles
	inputStyle = lipgloss.NewStyle().
			Background(surfaceColor).
			Foreground(textColor).
			Padding(0, 1).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(mutedColor)

	focusedInputStyle = lipgloss.NewStyle().
				Background(surfaceColor).
				Foreground(textColor).
				Padding(0, 1).
				Border(lipgloss.RoundedBorder()).
				BorderForeground(primaryColor)

	// Progress bar styles
	progressBarStyle = lipgloss.NewStyle().
				Background(surfaceColor).
				Foreground(primaryColor)

	// Help styles
	helpStyle = lipgloss.NewStyle().
			Foreground(mutedColor).
			Italic(true).
			Padding(1, 0)

	keyStyle = lipgloss.NewStyle().
			Foreground(primaryColor).
			Bold(true)

	descStyle = lipgloss.NewStyle().
			Foreground(mutedColor)

	// RSSI indicator styles
	rssiStrongStyle = lipgloss.NewStyle().
			Foreground(secondaryColor).
			Bold(true)

	rssiMediumStyle = lipgloss.NewStyle().
			Foreground(warningColor).
			Bold(true)

	rssiWeakStyle = lipgloss.NewStyle().
			Foreground(dangerColor).
			Bold(true)
)

// Helper functions for styling
func StyleButton(text string, focused bool, danger bool) string {
	if danger {
		return dangerButtonStyle.Render(text)
	}
	if focused {
		return focusedButtonStyle.Render(text)
	}
	return buttonStyle.Render(text)
}

func StyleListItem(text string, selected bool) string {
	if selected {
		return selectedListItemStyle.Render(text)
	}
	return listItemStyle.Render(text)
}

func StyleStatus(text string, connected bool) string {
	if connected {
		return statusConnectedStyle.Render(text)
	}
	return statusDisconnectedStyle.Render(text)
}

func StyleInput(text string, focused bool) string {
	if focused {
		return focusedInputStyle.Render(text)
	}
	return inputStyle.Render(text)
}

func StyleContainer(content string, focused bool) string {
	if focused {
		return focusedContainerStyle.Render(content)
	}
	return containerStyle.Render(content)
}

func StyleRSSI(rssi int) lipgloss.Style {
	switch {
	case rssi >= -60:
		return rssiStrongStyle
	case rssi >= -80:
		return rssiMediumStyle
	default:
		return rssiWeakStyle
	}
}

func FormatRSSI(rssi int) string {
	indicator := ""
	switch {
	case rssi >= -50:
		indicator = "████"
	case rssi >= -60:
		indicator = "███░"
	case rssi >= -70:
		indicator = "██░░"
	case rssi >= -80:
		indicator = "█░░░"
	default:
		indicator = "░░░░"
	}

	return StyleRSSI(rssi).Render(indicator + " " + lipgloss.NewStyle().Render(fmt.Sprintf("%d dBm", rssi)))
}
