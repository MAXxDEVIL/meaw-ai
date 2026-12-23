package tui

import (
	"os"
	"strings"
	"testing"

	"charm.land/bubbletea/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/auth"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/zalando/go-keyring"
)

func TestLoginAndSwitch(t *testing.T) {
	m := workspace(t)
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	t.Setenv("DEMO_KEY", "")
	m.cfg.Profiles["cloud"] = config.Profile{BaseURL: "https://example.com", KeyEnv: "DEMO_KEY", Model: "one"}
	m.input.SetValue("/login cloud")
	m.submit()
	const secret = "mock-value-never-print"
	updated, _ := m.Update(tea.PasteMsg{Content: secret})
	m = updated.(Model)
	if strings.Contains(m.render(), secret) || !strings.Contains(m.render(), "***") {
		t.Fatal("key input not masked")
	}
	m.loginKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if key, _, err := auth.Resolve(t.Context(), m.cfg.Profiles["cloud"]); err != nil || key != secret {
		t.Fatal("key not saved")
	}
	m.record()
	data, err := os.ReadFile(m.log.path)
	if err != nil || strings.Contains(string(data), secret) {
		t.Fatal("journal should exclude credentials")
	}
	m.models()
	if !m.pickingModel || len(m.choices) != 2 {
		t.Fatal("model picker failed")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	updated, _ = updated.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.cfg.Default != "cloud" || m.log.path != "" {
		t.Fatal("profile change failed")
	}
	m.selectModel("cloud custom")
	m.record()
	restored := New(m.cfg)
	if err := restored.resume(m.log.path); err != nil || restored.profile().Model != "custom" {
		t.Fatal("model override lost")
	}
	m.credentials("/logout")
	if _, _, err := auth.Resolve(t.Context(), m.profile()); err == nil {
		t.Fatal("credential remained after logout")
	}
}
