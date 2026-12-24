package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
)

func TestCat(t *testing.T) {
	m := workspace(t)
	m.events = make(chan agent.Event)
	m.cancel = func() {}
	m.chat = "Meaw: "
	update := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	update(agent.Event{Activity: agent.Thinking})
	for _, size := range [][2]int{{80, 24}, {32, 14}, {32, 9}} {
		m.width, m.height = size[0], size[1]
		frames := make(map[string]bool)
		for range 40 {
			update(pulse{m.events})
			view := m.render()
			if !strings.Contains(view, "Thinking") || !strings.Contains(view, "Esc") || lipgloss.Width(view) > m.width || lipgloss.Height(view) > m.height {
				t.Fatal(view)
			}
			frames[view] = true
		}
		if len(frames) < 8 {
			t.Fatal("cat barely moved")
		}
	}
	update(agent.Event{Activity: agent.Working})
	if !strings.Contains(m.render(), "Working") {
		t.Fatal(m.render())
	}
	update(agent.Event{Approval: make(chan bool, 1), Text: "review"})
	frame := m.cat.frame
	update(pulse{m.events})
	if m.cat.frame != frame || strings.Contains(m.render(), "Working") {
		t.Fatal("cat interrupted approval")
	}
	update(tea.KeyPressMsg{Code: 'y'})
	update(agent.Event{Activity: agent.Writing, Text: "hello"})
	if m.showCat() || m.chat != "Meaw: hello" {
		t.Fatal("animation leaked into chat")
	}
	update(agent.Event{Activity: agent.Finished})
	update(end{})
	if !strings.Contains(m.render(), "(^‿^)") {
		t.Fatal(m.render())
	}
}

func TestNavigation(t *testing.T) {
	var m tea.Model = New(config.Config{})
	for _, step := range []struct {
		msg           tea.Msg
		want          string
		width, height int
	}{
		{tea.WindowSizeMsg{Width: 80, Height: 24}, "> Chat", 80, 24},
		{tea.KeyPressMsg{Code: tea.KeyTab}, "> Plan", 80, 24},
		{tea.WindowSizeMsg{Width: 32, Height: 9}, "> Plan", 32, 9},
		{tea.KeyPressMsg{Code: tea.KeyF1}, "Shortcuts", 32, 9},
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

func TestReview(t *testing.T) {
	reply := make(chan bool, 1)
	var m tea.Model = New(config.Config{})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	m, _ = m.Update(agent.Event{Text: strings.Repeat("line\n", 4), Approval: reply})
	m, _ = m.Update(tea.KeyPressMsg{Code: 'y'})
	if len(reply) != 0 {
		t.Fatal("accepted hidden content")
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	_, _ = m.Update(tea.KeyPressMsg{Code: 'y'})
	if len(reply) != 1 || !<-reply {
		t.Fatal("review failed")
	}
}

func TestEditPlan(t *testing.T) {
	reply := make(chan []string, 1)
	var m tea.Model = New(config.Config{})
	for _, msg := range []tea.Msg{
		tea.WindowSizeMsg{Width: 80, Height: 20},
		agent.Event{Plan: reply, Tasks: []string{"First", "Second"}},
		tea.KeyPressMsg{Code: tea.KeyDown},
		tea.KeyPressMsg{Code: 'e'},
		tea.KeyPressMsg{Code: 'x', Text: "x"},
		tea.KeyPressMsg{Code: tea.KeyEnter},
	} {
		m, _ = m.Update(msg)
	}
	if len(reply) != 0 {
		t.Fatal("editing approved plan")
	}
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	select {
	case tasks := <-reply:
		if len(tasks) != 2 || tasks[1] != "Secondx" {
			t.Fatal(tasks)
		}
	default:
		t.Fatal("approval missing")
	}
}
