package tui

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
	"github.com/MAXxDEVIL/meaw-ai/internal/auth"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
)

func (m Model) profile() config.Profile {
	p := m.cfg.Profiles[m.cfg.Default]
	if m.override != "" {
		p.Model = m.override
	}
	return p
}

func (m *Model) models() {
	m.pickingModel = true
	m.choice = 0
	for _, name := range slices.Sorted(maps.Keys(m.cfg.Profiles)) {
		p := m.cfg.Profiles[name]
		if name == m.cfg.Default {
			p = m.profile()
		}
		label := p.Model
		if label == "" {
			label = "auto"
		}
		if name == m.cfg.Default {
			m.choice = len(m.choices)
		}
		arg := name
		if m.override != "" && name == m.cfg.Default {
			arg += " " + m.override
		}
		m.choices = append(m.choices, choice{arg, name + "  " + label})
	}
}

func (m *Model) selectModel(arg string) {
	fields := strings.Fields(arg)
	if len(fields) == 0 || len(fields) > 2 {
		m.chat += "\nUse /model PROFILE [MODEL_ID]"
		return
	}
	name := fields[0]
	if _, ok := m.cfg.Profiles[name]; !ok {
		m.chat += "\nUnknown profile. Try /model."
		return
	}
	m.cfg.Default = name
	m.override = ""
	if len(fields) == 2 {
		m.override = fields[1]
	}
	m.session = &agent.Session{}
	m.log = journal{}
	m.diffs = nil
	m.history = nil
	m.tasks = nil
	m.done = nil
	m.tokens = 0
	m.lastUsage = 0
	m.chat = "New chat: " + name + " " + m.profile().Model
}

type signIn struct {
	name    string
	secret  []rune
	cancel  context.CancelFunc
	link    string
	updates chan linkUpdate
}
type linkUpdate struct {
	url string
	err error
}

func (m *Model) credentials(command string) tea.Cmd {
	fields := strings.Fields(command)
	name := m.cfg.Default
	if len(fields) > 2 {
		m.chat += "\nUse a profile name only. Never type keys in chat."
		return nil
	}
	if len(fields) == 2 {
		name = fields[1]
	}
	p, ok := m.cfg.Profiles[name]
	if !ok || p.KeyEnv == "" {
		m.chat += "\nChoose a keyed profile with /model first."
		return nil
	}
	if fields[0] == "/logout" {
		if err := auth.Logout(p); err != nil {
			m.chat += "\n" + err.Error()
		} else {
			m.chat += "\nRemoved local credential for " + name + ". Environment keys still apply."
		}
		return nil
	}
	if os.Getenv(p.KeyEnv) != "" {
		m.chat += "\n" + p.KeyEnv + " is set. Unset it before linking this profile."
		return nil
	}
	m.login = &signIn{name: name}
	if fields[0] == "/login" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	updates := make(chan linkUpdate, 2)
	m.login.cancel = cancel
	m.login.updates = updates
	go func() {
		defer cancel()
		err := auth.Link(ctx, p, func(link string) {
			updates <- linkUpdate{url: link}
			opener := "xdg-open"
			if runtime.GOOS == "darwin" {
				opener = "open"
			}
			if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
				go func() { _ = exec.CommandContext(ctx, opener, link).Run() }()
			}
		})
		updates <- linkUpdate{err: err}
	}()
	return func() tea.Msg { return <-updates }
}

func (m *Model) loginKey(k tea.KeyPressMsg) {
	l := m.login
	if k.String() == "esc" || k.String() == "ctrl+c" {
		if l.cancel != nil {
			l.cancel()
			return
		}
		clear(l.secret)
		m.login = nil
		return
	}
	if l.cancel != nil {
		return
	}
	switch k.String() {
	case "backspace":
		if n := len(l.secret); n > 0 {
			l.secret[n-1] = 0
			l.secret = l.secret[:n-1]
		}
	case "enter":
		err := auth.Save(m.cfg.Profiles[l.name], string(l.secret))
		clear(l.secret)
		m.login = nil
		if err != nil {
			m.chat += "\n" + err.Error()
		} else {
			m.chat += "\nCredential saved for " + l.name + ". Use /model " + l.name
		}
	default:
		l.secret = append(l.secret, []rune(k.Text)...)
	}
}

func (m Model) loginView() (string, string) {
	l := m.login
	title := fmt.Sprintf("%s · %s", l.name, m.cfg.Profiles[l.name].BaseURL)
	footer := "Enter save · Esc cancel"
	if l.cancel != nil {
		title += "\n" + l.link
		footer = "Browser sign-in · Esc cancel"
	} else {
		title += "\nAPI key: " + strings.Repeat("*", min(20, len(l.secret)))
	}
	rows := lines(title, m.width)
	return strings.Join(rows[:min(len(rows), m.height-7)], "\n"), footer
}
