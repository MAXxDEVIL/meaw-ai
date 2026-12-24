package tui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/auth"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

func (m Model) status(name string) string {
	p := m.cfg.Profiles[name]
	mark := "  "
	if name == m.cfg.Default {
		mark, p = "* ", m.profile()
	}
	if p.Model == "" {
		p.Model = "auto"
	}
	return fmt.Sprintf("%s%s · %s · %s · %s", mark, name, p.Model, auth.Source(p), p.BaseURL)
}

func (m *Model) connect(args []string) tea.Cmd {
	m.choice = 0
	if len(args) == 0 {
		m.connectTitle = "Connect"
		m.choices = []choice{
			{"key", "Add API key"}, {"link", "Link browser account"},
			{"endpoint", "Add custom endpoint"}, {"scan", "Find local models"},
			{"remove", "Remove saved credential"}, {"list", "Status · " + m.status(m.cfg.Default)},
		}
		return nil
	}
	action := args[0]
	if action == "endpoint" {
		return m.endpoint(args[1:])
	}
	if len(args) == 1 {
		switch action {
		case "list":
			for _, name := range slices.Sorted(maps.Keys(m.cfg.Profiles)) {
				m.chat += "\n" + m.status(name)
			}
			return nil
		case "scan":
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			m.scan, m.stopScan = ctx, cancel
			m.connectTitle = "Scanning local models"
			m.choices = []choice{{"", "Esc to cancel"}}
			profiles := m.cfg.LocalProfiles()
			return func() tea.Msg {
				defer cancel()
				return scanModels(ctx, profiles)
			}
		}
	}
	command := map[string]string{"key": "/login", "link": "/link", "remove": "/logout"}[action]
	if command == "" || len(args) > 2 {
		m.chat += "\nUse /connect list, scan, endpoint, key, link or remove. Never enter keys in chat."
		return nil
	}
	if len(args) == 1 {
		for _, name := range slices.Sorted(maps.Keys(m.cfg.Profiles)) {
			p := m.cfg.Profiles[name]
			if p.KeyEnv == "" || (action == "link" && p.BaseURL != config.GeminiURL && p.BaseURL != config.RouterURL) {
				continue
			}
			m.choices = append(m.choices, choice{action + " " + name, m.status(name)})
		}
		if len(m.choices) == 0 {
			m.chat += "\nNo matching profiles."
		} else {
			m.connectTitle = "Connect · " + action
		}
		return nil
	}
	name := args[1]
	p, ok := m.cfg.Profiles[name]
	if !ok || p.KeyEnv == "" {
		m.chat += "\nChoose a keyed profile with /connect."
		return nil
	}
	if action == "link" && p.BaseURL != config.GeminiURL && p.BaseURL != config.RouterURL {
		m.chat += "\nBrowser login supports Gemini and OpenRouter."
		return nil
	}
	if action == "remove" {
		m.pending.Text = "Remove saved credential for " + name + " at " + p.BaseURL + "? Environment keys still apply."
		m.confirm = func(m *Model) { m.credentials("/logout " + name) }
		return nil
	}
	return m.credentials(command + " " + name)
}

func (m *Model) endpoint(args []string) tea.Cmd {
	keyed := len(args) > 0 && args[len(args)-1] == "--key"
	if keyed {
		args = args[:len(args)-1]
	}
	name, model := "custom", ""
	if len(args) > 0 && !strings.Contains(args[0], "://") {
		name, args = args[0], args[1:]
	}
	if len(args) < 1 || len(args) > 2 {
		m.chat += "\n/connect endpoint [name] URL [model] [--key]\nRemote URLs require HTTPS and a model. Use --key for masked key entry after saving."
		m.input.SetValue("/connect endpoint ")
		m.input.CursorEnd()
		return nil
	}
	if len(args) == 2 {
		model = args[1]
	}
	p, text, err := m.cfg.Endpoint(name, args[0], model, keyed)
	if err != nil {
		m.chat += "\nEndpoint: " + err.Error()
		return nil
	}
	m.pending.Text = "Append to ~/.meaw/config.toml:\n" + text
	m.confirm = func(m *Model) {
		if err := config.AppendProfile(text); err != nil {
			m.chat += "\nSave failed: " + err.Error()
			return
		}
		m.cfg.Profiles[name] = p
		m.chat += "\nSaved profile. Use /model " + name
		if keyed {
			m.credentials("/login " + name)
		}
	}
	return nil
}

type scanResult struct {
	ctx     context.Context
	choices []choice
}

func scanModels(ctx context.Context, profiles map[string]config.Profile) scanResult {
	results := make(chan []choice, len(profiles))
	for name, p := range profiles {
		go func() {
			ids, _ := (llm.Client{Profile: p}).ListModels(ctx)
			var rows []choice
			for _, id := range ids {
				rows = append(rows, choice{name + " " + id, name + " · " + id})
			}
			results <- rows
		}()
	}
	r := scanResult{ctx: ctx}
	for range profiles {
		r.choices = append(r.choices, (<-results)...)
	}
	slices.SortFunc(r.choices, func(a, b choice) int { return strings.Compare(a.path, b.path) })
	return r
}
