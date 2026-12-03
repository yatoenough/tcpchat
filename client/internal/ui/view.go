package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m Model) View() tea.View {
	var content string
	switch m.state {
	case stateChat, stateEnded:
		content = m.chatView()
	default:
		content = m.formView()
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "tcpchat"
	return v
}

// formView renders the login, connecting and key entry screens.
func (m Model) formView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("tcpchat"))
	b.WriteString("\n\n")

	switch m.state {
	case stateLogin:
		b.WriteString(labelStyle.Render("Server") + m.addrInput.View() + "\n")
		b.WriteString(labelStyle.Render("Username") + m.userInput.View() + "\n")
		if m.loginErr != "" {
			b.WriteString("\n" + errorStyle.Width(40).Render(m.loginErr) + "\n")
		}
		b.WriteString("\n" + hintStyle.Render("enter connect • tab switch field • ctrl+c quit"))

	case stateConnecting:
		b.WriteString("Connecting to " + m.addr + " as " + m.username + "…\n")
		b.WriteString("\n" + hintStyle.Render("esc cancel • ctrl+c quit"))

	case stateKeyEntry:
		b.WriteString(m.username + " is registered on " + m.addr + ".\n\n")
		b.WriteString(labelStyle.Render("Key") + m.keyInput.View() + "\n")
		b.WriteString("\n" + hintStyle.Render("enter log in • esc back • ctrl+c quit"))
	}

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, boxStyle.Render(b.String()))
}

// chatView renders the history, the input line and the status bar.
func (m Model) chatView() string {
	input := m.msgInput.View()
	if m.state == stateEnded {
		input = hintStyle.Render("enter quit • pgup/pgdown scroll")
	}

	return lipgloss.JoinVertical(lipgloss.Left, m.history.View(), input, m.statusBar())
}

func (m Model) statusBar() string {
	style, state := statusStyle, "connected"
	if m.state == stateEnded {
		style, state = statusOffStyle, "disconnected"
	}

	left := m.username + " @ " + m.addr + " • " + state
	if m.state == stateChat {
		left += fmt.Sprintf(" • e2e: %d", m.e2e.trusted())
	}
	right := "pgup/pgdown scroll • ctrl+c quit"

	text := left
	if gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 2; gap >= 1 {
		text = left + strings.Repeat(" ", gap) + right
	}
	// Truncate rather than wrap so the bar always stays one line high.
	return style.Width(m.width).Render(ansi.Truncate(text, max(0, m.width-2), "…"))
}
