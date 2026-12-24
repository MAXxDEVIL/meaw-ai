package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
)

func (m Model) planRows(width int, review bool) []string {
	if len(m.tasks) == 0 {
		return []string{"No tasks yet."}
	}
	var rows []string
	for i, task := range m.tasks {
		mark := "[ ]"
		if m.done[i+1] {
			mark = "[x]"
		}
		if review && i == m.selected {
			mark = " > "
		}
		rows = append(rows, lines(fmt.Sprintf("%s %d. %s", mark, i+1, task), width)...)
	}
	return rows
}

func (m Model) planWidth() int {
	if m.width < 64 {
		return m.width
	}
	return m.width - m.chatWidth()
}
func (m Model) planMax() int {
	return max(0, len(m.planRows(m.planWidth(), false))-max(1, m.height-7-m.extraRows()))
}
func (m Model) planView() string {
	rows := m.planRows(m.planWidth(), false)
	start := min(m.planScroll, m.planMax())
	return strings.Join(rows[start:min(len(rows), start+m.height-7-m.extraRows())], "\n")
}

func (m Model) reviewRows() []string {
	if m.pending.Plan != nil {
		return m.planRows(m.width, true)
	}
	if !m.pending.Diff {
		return lines(m.pending.Text, m.width)
	}
	var rows []string
	for line := range strings.SplitSeq(strings.TrimSuffix(m.pending.Text, "\n"), "\n") {
		style := lipgloss.NewStyle()
		switch {
		case strings.HasPrefix(line, "+"):
			style = style.Foreground(lipgloss.Color(m.cfg.Theme["success"]))
		case strings.HasPrefix(line, "-"):
			style = style.Foreground(lipgloss.Color(m.cfg.Theme["error"]))
		case strings.HasPrefix(line, "@@"):
			style = style.Foreground(lipgloss.Color(m.cfg.Theme["secondary"]))
		}
		for _, row := range lines(line, m.width) {
			rows = append(rows, style.Render(row))
		}
	}
	return rows
}

func (m Model) reviewPlan(key tea.KeyPressMsg) Model {
	switch key.String() {
	case "up", "down":
		if key.String() == "up" {
			m.selected = max(0, m.selected-1)
		} else {
			m.selected = min(len(m.tasks)-1, m.selected+1)
		}
		for i, line := range m.reviewRows() {
			if strings.HasPrefix(line, " > ") {
				m.scroll = min(i, m.reviewMax())
				break
			}
		}
	case "e":
		m.editing = true
		m.input.SetValue(m.tasks[m.selected])
		m.input.CursorEnd()
	case "enter", "d":
		if key.String() == "d" {
			m.tasks = nil
		} else if m.width < 32 || m.height < 9 || m.scroll != m.reviewMax() {
			return m
		}
		m.pending.Plan <- m.tasks
		m.pending = agent.Event{}
		m.scroll = 0
	}
	return m
}
