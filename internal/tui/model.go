package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

type Model struct {
	width, height         int
	plan, help            bool
	quitUntil             time.Time
	cfg                   config.Config
	input                 textinput.Model
	chat                  string
	history               []llm.Message
	events                <-chan agent.Event
	cancel                context.CancelFunc
	pending               agent.Event
	remember              string
	scroll, tokens, frame int
	session               *agent.Session
	planning, editing     bool
	tasks                 []string
	done                  map[int]bool
	selected, planScroll  int
	buf                   *buffer
	log                   journal
	choices               []choice
	diffs                 []string
	choice                int
	viewDiff              bool
	pickingModel          bool
	override              string
	login                 *signIn
	connectTitle          string
	confirm               func(*Model)
	scan                  context.Context
	stopScan              context.CancelFunc
}

func New(cfg config.Config) Model {
	in := textinput.New()
	in.Placeholder = "Ask meaw or /help"
	in.CharLimit = 8192
	in.SetVirtualCursor(true)
	in.Focus()
	return Model{cfg: cfg, input: in, session: &agent.Session{}}
}

func (Model) Init() tea.Cmd { return nil }

type pulse struct{}

func tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return pulse{} })
}

type end struct{}

func next(events <-chan agent.Event) tea.Cmd {
	return func() tea.Msg {
		e, ok := <-events
		if !ok {
			return end{}
		}
		return e
	}
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return ' '
		}
		return r
	}, s)
}

func (m *Model) submit() tea.Cmd {
	prompt := strings.TrimSpace(m.input.Value())
	m.input.Reset()
	m.scroll = 0
	m.plan = false
	switch {
	case prompt == "":
		return nil
	case prompt == "/quit":
		return tea.Quit
	case prompt == "/help":
		m.help = true
		return nil
	case prompt == "/status":
		return m.connect([]string{"list"})
	case strings.Fields(prompt)[0] == "/connect":
		return m.connect(strings.Fields(prompt)[1:])
	case prompt == "/config":
		p := m.profile()
		model := p.Model
		if model == "" {
			model = "auto"
		}
		m.chat += fmt.Sprintf("\n~/.meaw/config.toml\nProfile: %s\nModel: %s\nEndpoint: %s", m.cfg.Default, model, p.BaseURL)
		if p.KeyEnv != "" {
			m.chat += "\nKey variable: " + p.KeyEnv
		}
		return nil
	case prompt == "/open" || strings.HasPrefix(prompt, "/open "):
		m.open(strings.TrimSpace(strings.TrimPrefix(prompt, "/open")))
		return nil
	case prompt == "/resume" || prompt == "/sessions":
		m.sessions()
		return nil
	case prompt == "/diff":
		if len(m.diffs) == 0 {
			m.chat += "\nNo reviewed diffs."
			return nil
		}
		m.viewDiff = true
		m.pending = agent.Event{Diff: true, Text: strings.Join(m.diffs, "\n")}
		return nil
	case prompt == "/export":
		path, err := m.export()
		if err != nil {
			m.chat += "\nExport: " + err.Error()
		} else {
			m.chat += "\nExported: " + path
		}
		return nil
	case prompt == "/undo":
		path, err := m.session.Undo()
		if err != nil {
			m.chat += "\nUndo: " + err.Error()
			return nil
		}
		m.chat += "\nUndid change to " + path
		if len(m.history) > 0 {
			m.history = append(m.history, llm.Message{Role: "user", Content: fmt.Sprintf("I undid the last edit to %q. Read it again before editing.", path)})
		}
		m.tasks = nil
		m.record()
		return nil
	case prompt == "/plan":
		m.planning = !m.planning
		return nil
	case strings.HasPrefix(prompt, "/plan "):
		m.planning = true
		prompt = strings.TrimSpace(strings.TrimPrefix(prompt, "/plan "))
	case prompt == "/model":
		m.models()
		return nil
	case prompt == "/login" || strings.HasPrefix(prompt, "/login ") || prompt == "/logout" || strings.HasPrefix(prompt, "/logout ") || prompt == "/link" || strings.HasPrefix(prompt, "/link "):
		return m.credentials(prompt)
	case strings.HasPrefix(prompt, "/model "):
		m.selectModel(strings.TrimPrefix(prompt, "/model "))
		return nil
	case strings.HasPrefix(prompt, "/"):
		m.chat += "\nUnknown command. Try /help."
		return nil
	}
	m.chat += "\nYou: " + prompt + "\nMeaw: "
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	events := make(chan agent.Event, 16)
	m.events = events
	if m.planning {
		m.tasks = nil
		m.planScroll = 0
	}
	go m.session.Run(ctx, &llm.Client{Profile: m.profile()}, m.history, prompt, m.planning, events)
	return tea.Batch(next(events), tick())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case scanResult:
		if m.scan == msg.ctx {
			m.scan, m.stopScan, m.connectTitle = nil, nil, ""
			m.choices = msg.choices
			m.pickingModel = len(m.choices) > 0
			if !m.pickingModel {
				m.chat += "\nNo models found on local presets (11434, 1234, 8080). Check that a model is loaded."
			}
		}
	case linkUpdate:
		if m.login == nil {
			return m, nil
		}
		if msg.url != "" {
			m.login.link = msg.url
			updates := m.login.updates
			return m, func() tea.Msg { return <-updates }
		}
		if msg.err != nil {
			m.chat += "\nLogin: " + msg.err.Error()
		} else {
			m.chat += "\nLinked " + m.login.name + ". Use /model " + m.login.name
		}
		m.login = nil
	case agent.Event:
		if msg.Plan != nil {
			m.tasks = slices.Clone(msg.Tasks)
			m.done = make(map[int]bool)
			m.pending = msg
			m.selected, m.scroll = 0, 0
			m.help = false
		} else if msg.Completed > 0 {
			m.done[msg.Completed] = true
		} else if msg.Approval != nil {
			m.pending = msg
			m.help, m.plan = false, false
			m.scroll = 0
		} else {
			m.chat += msg.Text
			m.tokens += msg.Tokens
			if msg.History != nil {
				m.history = msg.History
			}
		}
		return m, next(m.events)
	case end:
		m.remember = ""
		if m.pending.Plan != nil {
			m.tasks = nil
		}
		if m.editing {
			m.input.Reset()
			m.editing = false
		}
		m.cancel()
		m.cancel = nil
		m.events = nil
		m.pending = agent.Event{}
		m.scroll = 0
		m.record()
	case pulse:
		if m.events != nil {
			m.frame++
			return m, tick()
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(max(1, m.width-5))
	case tea.PasteMsg:
		if m.login != nil {
			if m.login.cancel == nil {
				m.login.secret = append(m.login.secret, []rune(strings.TrimSpace(msg.Content))...)
			}
		} else if m.buf != nil {
			if !m.buf.discard && !m.buf.searching {
				m.buf.insert(msg.Content)
			}
		} else if m.events == nil && !m.help && len(m.choices) == 0 && !m.viewDiff && m.confirm == nil {
			m.input, _ = m.input.Update(msg)
		}
	case tea.KeyPressMsg:
		if m.login != nil {
			m.loginKey(msg)
			return m, nil
		}
		if m.buf != nil {
			m.edit(msg)
			return m, nil
		}
		if len(m.choices) > 0 {
			switch msg.String() {
			case "up":
				m.choice = max(0, m.choice-1)
			case "down":
				m.choice = min(len(m.choices)-1, m.choice+1)
			case "esc":
				if m.stopScan != nil {
					m.stopScan()
					m.scan, m.stopScan = nil, nil
				}
				m.connectTitle = ""
				m.choices = nil
				m.pickingModel = false
			case "e":
				if m.pickingModel {
					name, _, _ := strings.Cut(m.choices[m.choice].path, " ")
					m.input.SetValue("/model " + name + " ")
					m.input.CursorEnd()
					m.pickingModel = false
					m.choices = nil
				}
			case "enter":
				if m.connectTitle != "" {
					if m.scan != nil {
						return m, nil
					}
					args := strings.Fields(m.choices[m.choice].path)
					m.choices, m.connectTitle = nil, ""
					cmd := m.connect(args)
					return m, cmd
				}
				if m.pickingModel {
					m.selectModel(m.choices[m.choice].path)
					m.pickingModel = false
				} else if err := m.resume(m.choices[m.choice].path); err != nil {
					m.chat += "\nResume: " + err.Error()
				}
				m.choices = nil
			}
			return m, nil
		}
		if msg.String() == "ctrl+c" {
			if time.Now().Before(m.quitUntil) {
				if m.cancel != nil {
					m.cancel()
				}
				return m, tea.Quit
			}
			m.quitUntil = time.Now().Add(2 * time.Second)
			return m, tea.Tick(2*time.Second, func(t time.Time) tea.Msg { return t })
		}
		m.quitUntil = time.Time{}
		key := msg.String()
		if m.remember != "" {
			if key == "y" && m.width >= 32 && m.height >= 9 {
				err := m.session.Remember(m.pending.Command, m.remember == "always")
				if err != nil {
					m.chat += "\nCould not remember permission: " + err.Error()
				}
				m.pending.Approval <- err == nil
				m.pending = agent.Event{}
				m.scroll = 0
			}
			m.remember = ""
			return m, nil
		}
		if m.editing {
			switch key {
			case "enter":
				task := strings.TrimSpace(m.input.Value())
				if task == "" {
					return m, nil
				}
				m.tasks[m.selected] = task
				m.scroll = 0
			case "esc":
			default:
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
			m.input.Reset()
			m.editing = false
			return m, nil
		}
		if key == "esc" && m.cancel != nil {
			m.cancel()
			m.chat += "\nCancelled."
			return m, nil
		}
		if key == "pgup" || key == "pgdown" {
			step := max(1, m.height-8)
			if m.pending.Approval != nil || m.pending.Plan != nil || m.viewDiff || m.confirm != nil {
				if key == "pgup" {
					m.scroll = max(0, m.scroll-step)
				} else {
					m.scroll = min(m.reviewMax(), m.scroll+step)
				}
			} else if m.plan {
				if key == "pgup" {
					m.planScroll = max(0, m.planScroll-step)
				} else {
					m.planScroll = min(m.planMax(), m.planScroll+step)
				}
			} else if key == "pgup" {
				m.scroll = min(m.chatMax(), m.scroll+step)
			} else {
				m.scroll = max(0, m.scroll-step)
			}
			return m, nil
		}
		if m.confirm != nil {
			yes := key == "y" && m.width >= 32 && m.height >= 9 && m.scroll == m.reviewMax()
			if yes || key == "n" || key == "esc" {
				apply := m.confirm
				m.confirm, m.pending, m.scroll = nil, agent.Event{}, 0
				if yes {
					apply(&m)
				}
			}
			return m, nil
		}
		if m.viewDiff {
			if key == "esc" || key == "ctrl+o" {
				m.pending = agent.Event{}
				m.viewDiff = false
				m.scroll = 0
			}
			return m, nil
		}
		if m.pending.Plan != nil {
			return m.reviewPlan(msg), nil
		}
		if m.pending.Approval != nil {
			if m.pending.Command != "" && (key == "s" || key == "!") && m.width >= 32 && m.height >= 9 && m.scroll == m.reviewMax() {
				m.remember = "session"
				if key == "!" {
					m.remember = "always"
				}
				return m, nil
			}
			yes := key == "y" || m.pending.Diff && key == "a"
			if key == "n" || key == "r" || (yes && m.width >= 32 && m.height >= 9 && m.scroll == m.reviewMax()) {
				if m.pending.Diff {
					label := "Rejected"
					if yes {
						label = "Approved"
					}
					diff := label + "\n" + m.pending.Text
					m.diffs = append(m.diffs, diff)
					m.log.diffs = append(m.log.diffs, diff)
				}
				m.pending.Approval <- yes
				m.pending = agent.Event{}
				m.scroll = 0
			}
			return m, nil
		}
		switch key {
		case "ctrl+b":
			if m.events == nil && !m.help {
				m.input.SetValue("/open ")
				m.input.CursorEnd()
			}
		case "ctrl+o":
			if m.events == nil && !m.help && len(m.diffs) > 0 {
				m.viewDiff = true
				m.scroll = 0
				m.pending = agent.Event{Diff: true, Text: strings.Join(m.diffs, "\n")}
			}
		case "f1":
			m.help = !m.help
		case "esc":
			m.help = false
		case "ctrl+p":
			if m.events == nil {
				m.planning = !m.planning
				m.help = false
			}
		case "tab":
			m.help = false
			m.plan = !m.plan
		case "enter":
			if m.events == nil && !m.help {
				return m, m.submit()
			}
		default:
			if !m.help && m.events == nil {
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
		}
	default:
		if m.events == nil && m.login == nil && !m.help && m.buf == nil && len(m.choices) == 0 && !m.viewDiff {
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) chatWidth() int {
	if m.width >= 64 {
		return m.width * 3 / 5
	}
	return m.width
}
func lines(text string, width int) []string {
	return strings.Split(lipgloss.Wrap(safe(text), max(1, width-4), ""), "\n")
}
func (m Model) chatMax() int   { return max(0, len(lines(m.chat, m.chatWidth()))-max(1, m.height-7)) }
func (m Model) reviewMax() int { return max(0, len(m.reviewRows())-max(1, m.height-7)) }

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	if m.width < 32 || m.height < 9 {
		return lipgloss.NewStyle().MaxWidth(max(1, m.width)).MaxHeight(max(1, m.height)).
			Render("Resize to 32x9 or larger. Ctrl+C twice exits.")
	}
	accent := lipgloss.Color("#53DCC2")
	title := lipgloss.NewStyle().Bold(true).Foreground(accent)
	mode := "Chat"
	if m.planning {
		mode = "Plan"
	}
	if m.planning && m.events != nil && len(m.tasks) > 0 && m.pending.Plan == nil {
		mode = "Implement"
	}
	header := title.Render("  meaw") + fmt.Sprintf("  %s  %s  %d tokens", mode, safe(m.cfg.Default), m.tokens)
	footer := m.input.View()
	if m.events != nil {
		footer = fmt.Sprintf("  %c Working   Esc cancel", "|/-\\"[m.frame%4])
	}
	if time.Now().Before(m.quitUntil) {
		footer = "  Press Ctrl+C again to quit"
	}
	pane := func(width int, name, text string, active bool) string {
		border := lipgloss.Color("#727889")
		if active {
			border = accent
			name = title.Render("> " + name)
		}
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
			Padding(0, 1).Width(width).Height(m.height - 2).Render(name + "\n\n" + text)
	}
	chat := "Ctrl+P plan · F1 help"
	if m.chat != "" {
		rows := lines(m.chat, m.chatWidth())
		end := len(rows) - min(m.scroll, m.chatMax())
		chat = strings.Join(rows[max(0, end-(m.height-7)):end], "\n")
	}
	plan := m.planView()
	var body string
	switch {
	case m.login != nil:
		content, hint := m.loginView()
		body = pane(m.width, "Sign in", content, true)
		footer = hint
	case m.connectTitle != "":
		body = pane(m.width, m.connectTitle, m.picker(), true)
		footer = "↑↓ select · Enter open · Esc cancel"
	case m.pickingModel:
		body = pane(m.width, "Models", m.picker(), true)
		footer = "↑↓ select · Enter use · e model ID · Esc back"
	case m.buf != nil:
		label, content, hint := m.buf.view(m.planWidth()-4, m.height-7)
		body = pane(m.planWidth(), label, content, true)
		if m.width >= 64 {
			body = lipgloss.JoinHorizontal(lipgloss.Top, pane(m.chatWidth(), "Chat", chat, false), body)
		}
		footer = hint
	case len(m.choices) > 0:
		body = pane(m.width, "Saved sessions", m.picker(), true)
		footer = "↑↓ select  Enter open  Esc back"
	case m.pending.Plan != nil || m.pending.Approval != nil || m.viewDiff || m.confirm != nil:
		rows := m.reviewRows()
		start := min(m.scroll, m.reviewMax())
		name := "Approval"
		footer = "  y approve once   n deny"
		if m.confirm != nil {
			footer = "y confirm · n/Esc cancel"
		}
		if m.pending.Command != "" {
			footer = "y once n deny s session ! always"
		}
		if m.remember != "" {
			footer = "Auto-run here (" + m.remember + ")? y/n"
		}
		if m.pending.Diff {
			name = "File diff"
			footer = "  a accept   r reject"
		}
		if m.pending.Plan != nil {
			name = "Plan · ↑↓ select"
			footer = "Enter approve  e edit  d deny"
		}
		if start < m.reviewMax() {
			footer = "  PgDn review more   Esc stop"
		}
		if m.editing {
			name = "Edit task · Enter saves"
			footer = m.input.View()
		}
		if m.viewDiff {
			name = "Diff history"
			footer = "PgUp/PgDn scroll · Esc close"
		}
		body = pane(m.width, name, strings.Join(rows[start:min(len(rows), start+m.height-7)], "\n"), true)
	case m.help:
		help := lines("/connect  /status  /model\nCtrl+P plan · Tab pane\nCtrl+B open · Ctrl+O diffs\n/open PATH  /resume  /export\n/plan /undo /quit\n/login /link /logout PROFILE\n/config  /sessions  /diff", m.width)
		body = pane(m.width, "Shortcuts", strings.Join(help[:min(len(help), m.height-7)], "\n"), true)
		footer = "  PgUp/PgDn scroll · F1 help"
	case m.width >= 64:
		left := m.width * 3 / 5
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			pane(left, "Chat", chat, !m.plan), pane(m.width-left, "Plan", plan, m.plan))
	case m.plan:
		body = pane(m.width, "Plan", plan, true)
	default:
		body = pane(m.width, "Chat", chat, true)
	}
	row := lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(1)
	return row.Render(header) + "\n" + body + "\n" + row.Render(footer)
}
