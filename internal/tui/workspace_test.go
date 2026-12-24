package tui

import (
	"os"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

func workspace(t *testing.T) Model {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Chdir(t.TempDir())
	m := New(config.Config{Default: "local", Profiles: map[string]config.Profile{"local": {BaseURL: "http://localhost:11434/v1"}}})
	m.width, m.height = 80, 16
	return m
}

func TestEditor(t *testing.T) {
	m := workspace(t)
	const original = "\t猫\r\nsecond\r\n"
	if err := os.WriteFile("demo", []byte(original), 0644); err != nil {
		t.Fatal(err)
	}
	m.open("demo")
	m.edit(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	m.edit(tea.KeyPressMsg{Text: "second"})
	m.edit(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.buf.row != 1 || m.buf.col != 0 {
		t.Fatal("search missed")
	}
	m.edit(tea.KeyPressMsg{Text: "π"})
	m.edit(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.edit(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if got, err := os.ReadFile("demo"); err != nil || string(got) != "\t猫\r\nπ\r\nsecond\r\n" {
		t.Fatal(string(got), err)
	}
	m.edit(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.buf != nil {
		t.Fatal("clean buffer stayed open")
	}
	if _, err := m.session.Undo(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile("demo"); err != nil || string(got) != original {
		t.Fatal(string(got), err)
	}
	m.open("demo")
	m.buf.insert(strings.Repeat("猫", 200))
	for _, width := range []int{32, 64, 110} {
		m.width = width
		v := m.render()
		if lipgloss.Width(v) > width || lipgloss.Height(v) > m.height {
			t.Fatal("buffer overflow", width)
		}
	}
	if err := os.WriteFile("demo", []byte("external"), 0644); err != nil {
		t.Fatal(err)
	}
	m.edit(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if !strings.Contains(m.buf.status, "refused") {
		t.Fatal(m.buf.status)
	}
	m.edit(tea.KeyPressMsg{Code: tea.KeyEsc})
	if !m.buf.discard {
		t.Fatal("discarded without confirmation")
	}
	m.edit(tea.KeyPressMsg{Code: 'y'})
	if got, err := os.ReadFile("demo"); err != nil || string(got) != "external" {
		t.Fatal(string(got), err)
	}
}

func TestSessionRoundTrip(t *testing.T) {
	m := workspace(t)
	m.chat = "You: hello\nMeaw: Hi!"
	m.history = []llm.Message{{Role: "user", Content: "hello"}, {Role: "assistant", Content: "Hi!"}}
	m.tasks = []string{"test"}
	m.done = map[int]bool{1: true}
	m.log.diffs = []string{"Approved\n+example"}
	m.record()
	m.chat += "\nYou: second"
	m.history = append(m.history, llm.Message{Role: "user", Content: "second"})
	m.tokens = 33
	m.record()
	info, err := os.Stat(m.log.path)
	if err != nil || !info.Mode().IsRegular() || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	next := New(m.cfg)
	next.sessions(t.Context())
	if len(next.choices) != 1 || !strings.Contains(next.choices[0].label, "hello") {
		t.Fatal(next.choices)
	}
	if err := next.resume(t.Context(), next.choices[0].path); err != nil {
		t.Fatal(err)
	}
	if next.chat != m.chat || len(next.history) != 3 || next.tokens != 33 || !next.done[1] || len(next.diffs) != 1 {
		t.Fatal("session state lost")
	}
	path, err := next.export()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || strings.Count(string(data), "hello") != 1 || !strings.Contains(string(data), "second") {
		t.Fatal(string(data), err)
	}
	next.chat += "\ncontinued"
	next.record()
	if err := m.appendEntry(); err == nil {
		t.Fatal("stale session appended")
	}
	m.cfg.Profiles["local"] = config.Profile{BaseURL: "https://example.org"}
	if err := m.resume(t.Context(), m.log.path); err == nil {
		t.Fatal("endpoint change accepted")
	}
	t.Chdir(t.TempDir())
	next.sessions(t.Context())
	if len(next.choices) != 0 {
		t.Fatal("sessions crossed workspace")
	}
}
