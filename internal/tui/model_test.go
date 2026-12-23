package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func TestNavigation(t *testing.T) {
	var m tea.Model = Model{}
	for _, step := range []struct {
		msg           tea.Msg
		want          string
		width, height int
	}{
		{tea.WindowSizeMsg{Width: 80, Height: 24}, "> Chat", 80, 24},
		{tea.KeyPressMsg{Code: tea.KeyTab}, "> Plan", 80, 24},
		{tea.WindowSizeMsg{Width: 32, Height: 9}, "> Plan", 32, 9},
		{tea.KeyPressMsg{Code: '?'}, "Shortcuts", 32, 9},
		{tea.KeyPressMsg{Code: tea.KeyEsc}, "> Plan", 32, 9},
		{tea.WindowSizeMsg{Width: 16, Height: 3}, "Resize", 16, 3},
	} {
		m, _ = m.Update(step.msg)
		view := m.View().Content
		if !strings.Contains(view, step.want) || lipgloss.Width(view) > step.width || lipgloss.Height(view) > step.height {
			t.Fatalf("expected %q in %dx%d, got %q", step.want, step.width, step.height, view)
		}
	}
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	m, _ = m.Update(ctrlC)
	_, quit := m.Update(ctrlC)
	if quit == nil {
		t.Fatal("missing quit command")
	}
	if _, ok := quit().(tea.QuitMsg); !ok {
		t.Fatal("second Ctrl+C should quit")
	}
}
