package ui

import (
	"hash/fnv"
	"strings"

	"charm.land/lipgloss/v2"
)

var (
	accent = lipgloss.Color("#7D56F4")
	subtle = lipgloss.Color("#6C6C6C")
	red    = lipgloss.Color("#FF5F5F")

	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	labelStyle = lipgloss.NewStyle().Width(10).Foreground(subtle)
	hintStyle  = lipgloss.NewStyle().Foreground(subtle)
	errorStyle = lipgloss.NewStyle().Foreground(red)
	boxStyle   = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(1, 3)

	systemStyle    = lipgloss.NewStyle().Foreground(subtle).Italic(true)
	statusStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFDF5")).Background(accent).Padding(0, 1)
	statusOffStyle = statusStyle.Background(lipgloss.Color("#5F5F5F"))

	// Tags in front of chat messages that were not end-to-end encrypted, or
	// that came from a key the user has not trusted.
	plainTag      = hintStyle.Render("[unencrypted]") + " "
	unverifiedTag = errorStyle.Render("[unverified key]") + " "

	nameColors = []string{"#FF875F", "#5FD7FF", "#AFD75F", "#FFD75F", "#D787FF", "#5FFFAF", "#FF87AF", "#87AFFF"}
)

// nameStyle returns a stable color for a username, the same in every session.
func nameStyle(name string) lipgloss.Style {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(name)))
	c := nameColors[h.Sum32()%uint32(len(nameColors))]
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(c))
}

func chatLine(from, text string) string {
	return nameStyle(from).Render(from) + ": " + text
}

func systemLine(text string) string {
	return systemStyle.Render("* " + text)
}

func errorLine(text string) string {
	return errorStyle.Render("! " + text)
}
