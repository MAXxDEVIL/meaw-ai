package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

func send(m *Model, msgs ...tea.Msg) {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		*m = next.(Model)
	}
}

func key(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }

func TestComposerLayout(t *testing.T) {
	m := workspace(t)
	for _, width := range []int{32, 63, 64, 80, 120} {
		for _, height := range []int{9, 11, 22} {
			m.input.Reset()
			send(&m, tea.WindowSizeMsg{Width: width, Height: height})
			if !strings.Contains(m.render(), "meaw") {
				t.Fatal("missing greeting")
			}
			send(&m, tea.PasteMsg{Content: "猫\nsecond"}, tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt}, tea.PasteMsg{Content: "third"})
			if m.input.Value() != "猫\nsecond\nthird" || m.events != nil {
				t.Fatal(m.input.Value())
			}
			send(&m, tea.PasteMsg{Content: strings.Repeat("\nlong line of text 猫", 10)})
			view := m.render()
			if lipgloss.Width(view) > width || lipgloss.Height(view) != height || !strings.Contains(view, "long line") {
				t.Fatalf("%dx%d got %dx%d %q", width, height, lipgloss.Width(view), lipgloss.Height(view), view)
			}
		}
	}
}

func TestPaletteAndAgent(t *testing.T) {
	m := workspace(t)
	send(&m, key(tea.KeyF2), tea.KeyPressMsg{Text: "model"})
	if len(m.choices) != 1 || m.choices[0].path != "/model" {
		t.Fatal(m.choices)
	}
	send(&m, key(tea.KeyEnter))
	if m.input.Value() != "/model" || m.pickingModel {
		t.Fatal("palette should fill only")
	}
	send(&m, key(tea.KeyEnter), key(tea.KeyEsc))
	m.input.SetValue("/con")
	send(&m, key(tea.KeyRight))
	if m.input.Value() != "/connect" {
		t.Fatal(m.input.Value())
	}
	send(&m, key(tea.KeyF3), key(tea.KeyDown), key(tea.KeyEnter))
	if !m.planning {
		t.Fatal("plan selection failed")
	}
	send(&m, key(tea.KeyTab))
	if !m.plan {
		t.Fatal("lost pane shortcut")
	}
}

func TestChatTabs(t *testing.T) {
	m := workspace(t)
	m.chat = "saved"
	m.record()
	path := m.log.path
	original := m.session
	m.input.SetValue("猫\ndraft")
	send(&m, key(tea.KeyF7))
	if m.input.Value() != "" || m.session == original || m.log.path != "" {
		t.Fatal("shared session state")
	}
	m.input.SetValue("second")
	if cmd := m.readSessions(path); cmd != nil || m.tabCount() != 2 || m.input.Value() != "猫\ndraft" || m.session != original {
		t.Fatal(m.input.Value())
	}
	m.events = make(chan agent.Event)
	send(&m, key(tea.KeyF6))
	if m.active != 0 {
		t.Fatal("switched during request")
	}
	m.events = nil
	send(&m, key(tea.KeyF6))
	if m.input.Value() != "second" {
		t.Fatal("lost draft")
	}
	m.input.SetValue("/close")
	send(&m, key(tea.KeyEnter))
	if m.tabCount() != 1 || m.chat != "saved" || m.input.Value() != "猫\ndraft" {
		t.Fatal("close lost session")
	}
}

func TestToolDetailsAndMarkdown(t *testing.T) {
	m := workspace(t)
	m.chat = "# Heading\n**bold**\n```go\nfunc main() {\n\x1b[2J"
	raw := m.chat
	text := strings.Join(m.transcript(10), "\n")
	if strings.Contains(text, "\x1b[2J") || !strings.Contains(text, "func") || !strings.Contains(text, "\x1b[") || m.chat != raw {
		t.Fatal(text)
	}
	call := llm.Call{ID: "a"}
	call.Function.Name = "read_file"
	call.Function.Arguments = `{"path":"demo"}`
	m.history = []llm.Message{{Role: "assistant", Calls: []llm.Call{call}}, {Role: "tool", CallID: "a", Content: "result text"}}
	send(&m, key(tea.KeyF4))
	if !strings.Contains(m.render(), "read_file") || strings.Contains(m.render(), "result text") {
		t.Fatal(m.render())
	}
	send(&m, key(tea.KeyEnter))
	if !strings.Contains(m.render(), "result text") {
		t.Fatal(m.render())
	}
	send(&m, key(tea.KeyEsc), key(tea.KeyEsc))
	if !m.composing() {
		t.Fatal("menu still open")
	}
}

func TestResizeApproval(t *testing.T) {
	m := workspace(t)
	reply := make(chan bool, 1)
	send(&m, agent.Event{Approval: reply, Text: strings.Repeat("read\n", 20)}, key(tea.KeyPgDown),
		tea.WindowSizeMsg{Width: 32, Height: 9}, key(tea.KeyF2), key('y'))
	if m.scroll != 0 || len(reply) > 0 || m.menu != "" {
		t.Fatal("resize bypassed review")
	}
}

func TestSessionLoading(t *testing.T) {
	m := workspace(t)
	m.chat = "first"
	m.tokens, m.lastUsage = 22, 7
	m.record()
	next := New(m.cfg)
	cmd := next.readSessions("")
	send(&next, key(tea.KeyEsc), cmd())
	if len(next.choices) > 0 || next.loading != nil {
		t.Fatal("stale load reopened")
	}
	cmd = next.readSessions("")
	send(&next, cmd())
	if len(next.choices) != 1 {
		t.Fatal(next.choices)
	}
	opened, cmd := next.Update(key(tea.KeyEnter))
	next = opened.(Model)
	send(&next, cmd())
	if next.chat != "first" || next.tokens != 22 || next.lastUsage != 7 || next.active != 1 {
		t.Fatal("session not restored")
	}
}
