package tui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"charm.land/bubbletea/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/auth"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/zalando/go-keyring"
)

func TestConnect(t *testing.T) {
	m := workspace(t)
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	t.Setenv("DEMO_KEY", "")
	m.cfg.Profiles["cloud"] = config.Profile{BaseURL: config.RouterURL, Model: "demo", KeyEnv: "DEMO_KEY"}
	press := func(code rune) {
		next, _ := m.Update(tea.KeyPressMsg{Code: code})
		m = next.(Model)
	}
	submit := func(s string) {
		m.input.SetValue(s)
		press(tea.KeyEnter)
	}
	submit("/connect")
	if !strings.Contains(m.render(), "Add API key") {
		t.Fatal(m.render())
	}
	press(tea.KeyEnter)
	press(tea.KeyEnter)
	if m.login == nil || m.login.name != "cloud" {
		t.Fatal("missing key prompt")
	}
	m.login.secret = []rune("hidden-value")
	press(tea.KeyEnter)
	submit("/status")
	if !strings.Contains(m.chat, "keyring") || strings.Contains(m.chat, "hidden-value") {
		t.Fatal("unsafe or missing status")
	}
	submit("/connect remove cloud")
	press('y')
	if auth.Source(m.cfg.Profiles["cloud"]) != "unset" {
		t.Fatal("credential still present")
	}
	submit("/connect link")
	if len(m.choices) != 1 || m.choices[0].path != "link cloud" {
		t.Fatal(m.choices)
	}
	press(tea.KeyEsc)
	submit("/connect key cloud secret")
	if m.login != nil || strings.Contains(m.chat, "secret") {
		t.Fatal("accepted inline key")
	}
	submit("/connect endpoint demo http://127.0.0.1:8000/v1")
	press('n')
	if _, exists := m.cfg.Profiles["demo"]; exists {
		t.Fatal("saved without approval")
	}
	submit("/connect endpoint demo http://127.0.0.1:8000/v1")
	press('y')
	if m.cfg.Profiles["demo"].BaseURL != "http://127.0.0.1:8000/v1" {
		t.Fatal(m.render())
	}
}

func TestConnectScan(t *testing.T) {
	m := workspace(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"data":[{"id":"demo"}]}`)
	}))
	defer server.Close()
	m.cfg.Profiles["local"] = config.Profile{BaseURL: server.URL}
	m.input.SetValue("/connect scan")
	cmd := m.submit()
	result := scanModels(m.scan, m.cfg.Profiles)
	next, _ := m.Update(result)
	next, _ = next.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if next.(Model).profile().Model != "demo" {
		t.Fatal("scan selection failed")
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	next, _ = next.Update(cmd())
	if len(next.(Model).choices) != 0 {
		t.Fatal("cancelled scan reopened")
	}
}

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
	if err := restored.resume(t.Context(), m.log.path); err != nil || restored.profile().Model != "custom" {
		t.Fatal("model override lost")
	}
	m.credentials("/logout")
	if _, _, err := auth.Resolve(t.Context(), m.profile()); err == nil {
		t.Fatal("credential remained after logout")
	}
}
