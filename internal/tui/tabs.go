package tui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

// Only conversation state travels between tabs. Dialogs and live operations
// belong to the foreground UI and must finish before switching tabs.
type conversation struct {
	profileName, override, draft string
	chat                         string
	history                      []llm.Message
	session                      *agent.Session
	log                          journal
	diffs, tasks                 []string
	done                         map[int]bool
	planning                     bool
	tokens, lastUsage            int
}

func (m Model) tabCount() int { return max(1, len(m.tabs)) }

func (m *Model) park() {
	if len(m.tabs) == 0 {
		m.tabs = make([]conversation, 1)
	}
	m.profileName, m.draft = m.cfg.Default, m.input.Value()
	m.tabs[m.active] = m.conversation
}

func (m *Model) activate(i int) {
	m.active = i
	m.conversation = m.tabs[i]
	m.tabs[i] = conversation{}
	m.cfg.Default = m.profileName
	m.input.SetValue(m.draft)
	m.draft = ""
	m.scroll, m.planScroll, m.completion = 0, 0, 0
	m.plan, m.hideSuggestions = false, false
	m.happyUntil = time.Time{}
}

func (m *Model) switchTab(i int) {
	if i != m.active {
		m.park()
		m.activate(i)
	}
}

func (m *Model) newTab() {
	m.park()
	m.tabs = append(m.tabs, conversation{session: &agent.Session{}, profileName: m.cfg.Default, override: m.override})
	m.activate(len(m.tabs) - 1)
}

func (m *Model) closeTab() {
	if len(m.tabs) < 2 {
		m.chat += "\nKeep one chat open. Use /new for another."
		return
	}
	m.tabs = slices.Delete(m.tabs, m.active, m.active+1)
	m.activate(min(m.active, len(m.tabs)-1))
}

type sessionResult struct {
	ctx     context.Context
	loaded  conversation
	choices []choice
	message string
}

func (m *Model) readSessions(path string) tea.Cmd {
	m.choices = nil
	if path != "" {
		if path == m.log.path {
			return nil
		}
		for i, tab := range m.tabs {
			if tab.log.path == path {
				m.switchTab(i)
				return nil
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.loading, m.stopLoading = ctx, cancel
	cfg := m.cfg
	cfg.Profiles = maps.Clone(cfg.Profiles)
	return func() tea.Msg {
		defer cancel()
		loaded := Model{cfg: cfg}
		if path == "" {
			loaded.sessions(ctx)
			return sessionResult{ctx: ctx, choices: loaded.choices, message: loaded.chat}
		}
		if err := loaded.resume(ctx, path); err != nil {
			return sessionResult{ctx: ctx, message: "\nResume: " + err.Error()}
		}
		loaded.profileName = loaded.cfg.Default
		return sessionResult{ctx: ctx, loaded: loaded.conversation}
	}
}

func (m Model) tabLabel() string {
	if len(m.tabs) < 2 {
		return ""
	}
	if m.width < 80 || len(m.tabs) > 5 {
		return fmt.Sprintf("[%d/%d] ", m.active+1, len(m.tabs))
	}
	var b strings.Builder
	for i := range m.tabs {
		if i == m.active {
			fmt.Fprintf(&b, "[%d] ", i+1)
		} else {
			fmt.Fprintf(&b, " %d  ", i+1)
		}
	}
	return b.String()
}

func (m Model) usage() string {
	total, last := "—", "—"
	if m.tokens > 0 {
		total = fmt.Sprint(m.tokens)
	}
	if m.lastUsage > 0 {
		last = fmt.Sprint(m.lastUsage)
	}
	return fmt.Sprintf(" · %s tokens · last input %s", total, last)
}
