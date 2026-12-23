package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type Model struct {
	width, height int
	plan, help    bool
	quitUntil     time.Time
}

func (Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			if time.Now().Before(m.quitUntil) {
				return m, tea.Quit
			}
			m.quitUntil = time.Now().Add(2 * time.Second)
			return m, tea.Tick(2*time.Second, func(t time.Time) tea.Msg { return t })
		}
		m.quitUntil = time.Time{}
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "?":
			m.help = !m.help
		case "esc":
			m.help = false
		case "tab", "ctrl+p":
			m.help = false
			m.plan = !m.plan
		}
	}
	return m, nil
}

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	if m.width < 32 || m.height < 9 {
		return lipgloss.NewStyle().MaxWidth(max(1, m.width)).MaxHeight(max(1, m.height)).
			Render("Resize to 32x9 or larger. q exits.")
	}
	accent := lipgloss.Color("#53DCC2")
	title := lipgloss.NewStyle().Bold(true).Foreground(accent)
	header := title.Render("  meaw") + "   /   offline"
	footer := "  Tab switch   ? help   q quit"
	if time.Now().Before(m.quitUntil) {
		footer = "  Press Ctrl+C again to quit"
	}
	pane := func(width int, name, text string, active bool) string {
		border := lipgloss.Color("#727889")
		if active {
			border = accent
			name = title.Render("> " + name)
		}
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
			Padding(0, 1).Width(width - 2).Height(m.height - 4).Render(name + "\n\n" + text)
	}
	const chat = "No model connected."
	const plan = "No tasks yet."
	var body string
	switch {
	case m.help:
		body = pane(m.width, "Shortcuts", "Tab / Ctrl+P  Switch pane\n? / Esc       Close help\nq / Ctrl+C x2 Quit", true)
	case m.width >= 64:
		left := m.width * 3 / 5
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			pane(left, "Chat", chat, !m.plan), pane(m.width-left, "Plan", plan, m.plan))
	case m.plan:
		body = pane(m.width, "Plan", plan, true)
	default:
		body = pane(m.width, "Chat", chat, true)
	}
	return header + "\n" + body + "\n" + footer
}
