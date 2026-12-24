package tui

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

var commands = []choice{
	{"/connect", "Connect a provider"}, {"/model", "Select model · F5"}, {"/agent", "Select agent · F3"},
	{"/plan", "Toggle planning · Ctrl+P"}, {"/tools", "Inspect tool calls · F4"},
	{"/new", "New tab · F7"}, {"/next", "Next tab · F6"}, {"/close", "Close tab"},
	{"/sessions", "Resume saved chat"}, {"/resume", "Resume saved chat"},
	{"/open ", "Open file · Ctrl+B"}, {"/diff", "Review diffs · Ctrl+O"}, {"/undo", "Undo file change"},
	{"/export", "Export chat"}, {"/config", "Show configuration"}, {"/status", "Connection status"},
	{"/login", "Save API key"}, {"/link", "Browser sign-in"}, {"/logout", "Remove credential"},
	{"/commands", "Search commands · F2"}, {"/help", "Shortcuts · F1"}, {"/quit", "Quit Meaw"},
}

func commandMatches(query string, prefix bool) []choice {
	var items []choice
	for _, cmd := range commands {
		label := strings.TrimSpace(cmd.path) + "  " + cmd.label
		if (prefix && strings.HasPrefix(cmd.path, query)) || (!prefix && strings.Contains(strings.ToLower(label), strings.ToLower(query))) {
			items = append(items, choice{cmd.path, label})
		}
	}
	return items
}

func (m Model) helpRows() []string {
	text := "F2 search · Tab switch pane\nEnter send · Alt+Enter newline\n/ then ↑↓ and Right complete\nPgUp/PgDn scroll · Esc back"
	for _, c := range commandMatches("", false) {
		text += "\n" + c.label
	}
	return lines(text, m.width)
}

func (m Model) suggestions() []choice {
	if !m.composing() || m.hideSuggestions {
		return nil
	}
	v := m.input.Value()
	if !strings.HasPrefix(v, "/") || strings.ContainsAny(v, " \n\t") {
		return nil
	}
	return commandMatches(v, true)
}

func (m *Model) navigation(key string) bool {
	matches := m.suggestions()
	if n := len(matches); n > 0 {
		switch key {
		case "up":
			m.completion = (m.completion + n - 1) % n
			return true
		case "down":
			m.completion = (m.completion + 1) % n
			return true
		case "right":
			if m.input.Column() == len(m.input.Value()) {
				m.input.SetValue(matches[m.completion%n].path)
				m.hideSuggestions = true
				return true
			}
		case "esc":
			m.hideSuggestions = true
			return true
		}
	}
	m.completion = 0
	m.hideSuggestions = false
	switch key {
	case "f2":
		m.openMenu("Commands")
	case "f3":
		m.openMenu("Agents")
	case "f4":
		m.openMenu("Tools")
	case "f5":
		m.models()
	case "f6":
		m.switchTab((m.active + 1) % m.tabCount())
	case "f7":
		m.newTab()
	default:
		return false
	}
	return true
}

func (m *Model) openMenu(name string) {
	m.menu, m.query, m.choice = name, "", 0
	switch name {
	case "Agents":
		m.choices = []choice{{"build", "Build · edit with approval"}, {"plan", "Plan · review tasks before edits"}}
		if m.planning {
			m.choice = 1
		}
	case "Commands":
		m.choices = commandMatches("", false)
	case "Tools":
		m.choices = m.toolChoices()
	}
}

func (m *Model) menuKey(k tea.KeyPressMsg) {
	if m.viewDiff {
		switch k.String() {
		case "pgdown", "down":
			m.scroll = min(m.reviewMax(), m.scroll+max(1, m.height-8))
		case "pgup", "up":
			m.scroll = max(0, m.scroll-max(1, m.height-8))
		case "esc", "enter":
			m.viewDiff = false
			m.pending.Text = ""
			m.scroll = 0
		}
		return
	}
	switch k.String() {
	case "esc":
	case "up":
		m.choice = max(0, m.choice-1)
		return
	case "down":
		m.choice = max(0, min(len(m.choices)-1, m.choice+1))
		return
	case "enter":
		if len(m.choices) == 0 {
			return
		}
		path := m.choices[m.choice].path
		switch m.menu {
		case "Agents":
			m.planning = path == "plan"
		case "Commands":
			// Fill only. Destructive commands still require an explicit submit.
			if v := m.input.Value(); v != "" && !strings.HasPrefix(v, "/") {
				m.chat += "\nFinish your draft before inserting a command."
			} else {
				m.input.SetValue(path)
				m.hideSuggestions = true
			}
		case "Tools":
			m.viewDiff = true
			m.pending.Text = path
			m.scroll = 0
			return
		}
	default:
		if m.menu != "Commands" {
			return
		}
		if k.String() == "backspace" {
			_, size := utf8.DecodeLastRuneInString(m.query)
			m.query = m.query[:len(m.query)-size]
		} else if len(m.query) < 128 {
			m.query += k.Text
		}
		m.choices = commandMatches(m.query, false)
		m.choice = 0
		return
	}
	m.menu, m.query, m.choices = "", "", nil
}
