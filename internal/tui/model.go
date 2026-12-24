package tui

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

type Model struct {
	loading     context.Context
	stopLoading context.CancelFunc
	conversation
	tabs                 []conversation
	active               int
	menu, query          string
	completion           int
	hideSuggestions      bool
	width, height        int
	plan, help           bool
	quitUntil            time.Time
	cfg                  config.Config
	input                textarea.Model
	workspaceName        string
	events               <-chan agent.Event
	cancel               context.CancelFunc
	pending              agent.Event
	remember             string
	scroll               int
	cat                  cat
	happyUntil           time.Time
	editing              bool
	selected, planScroll int
	buf                  *buffer
	choices              []choice
	choice               int
	viewDiff             bool
	pickingModel         bool
	login                *signIn
	connectTitle         string
	confirm              func(*Model)
	scan                 context.Context
	stopScan             context.CancelFunc
}

func New(cfg config.Config) Model {
	theme := config.DefaultTheme()
	maps.Copy(theme, cfg.Theme)
	cfg.Theme = theme
	dir, _ := os.Getwd()
	in := textarea.New()
	in.ShowLineNumbers = false
	in.Prompt = "› "
	in.MaxContentHeight = 8192
	in.DynamicHeight = true
	in.MaxHeight = 5
	in.MaxWidth = 0
	in.SetHeight(1)
	styles := textarea.DefaultDarkStyles()
	styles.Focused.Prompt = lipgloss.NewStyle().Foreground(lipgloss.Color(theme["secondary"]))
	styles.Focused.CursorLine = lipgloss.NewStyle()
	styles.Focused.Placeholder = lipgloss.NewStyle().Foreground(lipgloss.Color(theme["muted"]))
	in.SetStyles(styles)
	in.Placeholder = "Ask Meaw · / commands"
	in.CharLimit = 8192
	in.SetVirtualCursor(true)
	in.Focus()
	return Model{cfg: cfg, input: in, workspaceName: filepath.Base(dir), conversation: conversation{session: &agent.Session{}}}
}

func (Model) Init() tea.Cmd { return nil }

type pulse struct{ events <-chan agent.Event }

func tick(events <-chan agent.Event) tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return pulse{events} })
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
	m.hideSuggestions = false
	m.completion = 0
	m.scroll = 0
	m.plan = false
	switch {
	case prompt == "":
		return nil
	case prompt == "/quit":
		return tea.Quit
	case prompt == "/commands":
		m.openMenu("Commands")
		return nil
	case prompt == "/agent":
		m.openMenu("Agents")
		return nil
	case prompt == "/new":
		m.newTab()
		return nil
	case prompt == "/next":
		m.switchTab((m.active + 1) % m.tabCount())
		return nil
	case prompt == "/close":
		m.closeTab()
		return nil
	case prompt == "/tools":
		m.openMenu("Tools")
		return nil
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
		m.chat += "\nUsage" + m.usage()
		if p.KeyEnv != "" {
			m.chat += "\nKey variable: " + p.KeyEnv
		}
		return nil
	case prompt == "/open" || strings.HasPrefix(prompt, "/open "):
		m.open(strings.TrimSpace(strings.TrimPrefix(prompt, "/open")))
		return nil
	case prompt == "/resume" || prompt == "/sessions":
		return m.readSessions("")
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
	m.cat = cat{activity: agent.Thinking, blink: 9, twitch: 5}
	m.happyUntil = time.Time{}
	if m.planning {
		m.tasks = nil
		m.planScroll = 0
	}
	go m.session.Run(ctx, &llm.Client{Profile: m.profile()}, m.history, prompt, m.planning, events)
	return tea.Batch(next(events), tick(events))
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case sessionResult:
		if m.loading == msg.ctx {
			m.loading, m.stopLoading = nil, nil
			m.choices, m.choice = msg.choices, 0
			m.chat += msg.message
			if msg.loaded.session != nil {
				m.park()
				m.tabs = append(m.tabs, msg.loaded)
				m.activate(len(m.tabs) - 1)
			}
		}
		return m, nil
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
		if msg.Activity != 0 {
			m.cat.activity = msg.Activity
		}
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
			if msg.Activity == agent.Thinking || msg.InputTokens > 0 || msg.Tokens > 0 {
				m.lastUsage = msg.InputTokens
			}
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
		if m.cat.activity == agent.Finished {
			m.happyUntil = time.Now().Add(1500 * time.Millisecond)
			return m, tea.Tick(1500*time.Millisecond, func(t time.Time) tea.Msg { return t })
		}
	case pulse:
		if m.events != nil && msg.events == m.events {
			if m.showCat() {
				m.cat.advance()
			}
			return m, tick(m.events)
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.MaxHeight = min(5, max(1, m.height-8))
		m.input.SetWidth(max(3, m.width-2))
		m.scroll = 0
		m.remember = ""
	case tea.PasteMsg:
		if m.loading != nil {
			return m, nil
		}
		if m.menu != "" {
			return m, nil
		}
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
		if m.loading != nil {
			if msg.String() == "esc" || msg.String() == "ctrl+c" {
				m.stopLoading()
				m.loading, m.stopLoading = nil, nil
			}
			return m, nil
		}
		if m.menu != "" {
			m.menuKey(msg)
			return m, nil
		}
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
				} else {
					cmd := m.readSessions(m.choices[m.choice].path)
					return m, cmd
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
			if m.help {
				if key == "pgup" {
					m.scroll = max(0, m.scroll-step)
				} else {
					m.scroll = min(max(0, len(m.helpRows())-(m.height-7)), m.scroll+step)
				}
			} else if m.pending.Approval != nil || m.pending.Plan != nil || m.viewDiff || m.confirm != nil {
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
		if m.composing() && m.navigation(key) {
			return m, nil
		}
		switch key {
		case "alt+enter", "shift+enter", "ctrl+j":
			if m.events == nil && !m.help {
				m.input.InsertString("\n")
			}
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
			m.scroll = 0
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
		if m.composing() || m.editing {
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
func (m Model) composing() bool {
	return m.loading == nil && m.menu == "" && m.events == nil && !m.help && !m.viewDiff && m.confirm == nil && m.login == nil && m.buf == nil && len(m.choices) == 0 && m.pending.Approval == nil && m.pending.Plan == nil
}
func (m Model) extraRows() int {
	if m.composing() {
		return min(max(0, m.height-9), max(0, m.input.Height()-1))
	}
	return 0
}
func (m Model) welcome() string {
	width := m.chatWidth() - 4
	h := m.height - 7 - m.extraRows()
	brand := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(m.cfg.Theme["secondary"]))
	if h < 5 {
		return brand.Render(`=^.^=  meaw`) + "\n/ commands · F1 help"
	}
	logo := "  /\\_/\\    _ __ ___   ___  __ ___      __\n ( o.o )  | '_ ` _ \\ / _ \\/ _` \\ \\ /\\ / /\n  > ^ <   | | | | | |  __/ (_| |\\ V  V /\n          |_| |_| |_|\\___|\\__,_| \\_/\\_/"
	if width < 43 || h < 8 {
		logo = " /\\_/\\\n( o.o )  meaw\n > ^ <"
	}
	label := lipgloss.NewStyle().MaxWidth(width).MaxHeight(1).Render(safe(m.workspaceName + " · " + m.cfg.Default))
	greeting := brand.Render(logo) + "\n" + label + "\n/ commands · F1 help"
	if h >= 10 {
		greeting += "\n\nF2 commands   F3 agent\nF5 models     F7 new chat"
	}
	return greeting
}
func (m Model) chatMax() int {
	rows := len(lines(m.chat, m.chatWidth()))
	if m.showCat() && m.height >= 14 && rows > m.height-11 {
		// Scrolling collapses the cat into the footer, revealing the hidden rows.
		return max(1, rows-(m.height-7))
	}
	return max(0, rows-max(1, m.height-7-m.extraRows()))
}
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
	theme := m.cfg.Theme
	accent := lipgloss.Color(theme["primary"])
	title := lipgloss.NewStyle().Bold(true).Foreground(accent)
	mode := "Build"
	if m.planning {
		mode = "Plan"
	}
	if m.planning && m.events != nil && len(m.tasks) > 0 && m.pending.Plan == nil {
		mode = "Implement"
	}
	profile := safe(m.cfg.Default)
	if model := safe(m.profile().Model); model != "" && m.width >= 80 {
		profile += " / " + model
	}
	usage := m.usage()
	left := title.Render(" meaw") + " " + m.tabLabel() + mode + " · "
	if room := m.width - lipgloss.Width(left) - lipgloss.Width(usage); room > 6 {
		profile = lipgloss.NewStyle().MaxWidth(room).MaxHeight(1).Render(profile)
	}
	header := left + profile + usage
	if matches := m.suggestions(); len(matches) > 0 {
		header = title.Render(" "+matches[m.completion%len(matches)].label) + " · ↑↓ Right complete"
	}
	if time.Now().Before(m.happyUntil) {
		header = title.Render("  (^‿^)") + header
	}
	fullCat := m.showCat() && m.height >= 14 && m.scroll == 0 && !m.help && (m.width >= 64 || !m.plan)
	footer := ""
	if m.composing() {
		footer = m.input.View()
	}
	if m.events != nil {
		footer = "  Writing · Esc cancel"
		if fullCat {
			footer = "  Esc cancel"
		} else if m.showCat() {
			footer = title.Render(m.cat.draw(true)) + " Esc stop"
		}
	}
	if time.Now().Before(m.quitUntil) {
		footer = "  Press Ctrl+C again to quit"
	}
	pane := func(width int, name, text string, active bool) string {
		border := lipgloss.Color(theme["muted"])
		if active {
			border = accent
			name = title.Render("> " + name)
		}
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
			Foreground(lipgloss.Color(theme["text"])).Background(lipgloss.Color(theme["surface"])).
			Padding(0, 1).Width(width).Height(m.height - 2 - m.extraRows()).MaxHeight(m.height - 2 - m.extraRows()).Render(name + "\n\n" + text)
	}
	var chat string
	if m.chat == "" {
		chat = m.welcome()
	} else {
		available := m.height - 7 - m.extraRows()
		if fullCat {
			available -= 4
		}
		chat = strings.Join(m.transcript(available), "\n")
	}
	if fullCat {
		chat += "\n\n" + title.Render(m.cat.draw(false))
	}
	plan := m.planView()
	var body string
	switch {
	case m.loading != nil:
		body = pane(m.width, "Sessions", "Reading workspace journals…", true)
		footer = "Esc cancel"
	case m.menu != "" && !m.viewDiff:
		content := m.picker()
		if len(m.choices) == 0 {
			content = "No matches."
			if m.menu == "Tools" {
				content = "No completed tool calls."
			}
		}
		query := lipgloss.NewStyle().MaxWidth(m.width - 16).MaxHeight(1).Render(safe(m.query))
		body = pane(m.width, m.menu+" "+query, content, true)
		footer = "↑↓ choose · Enter · Esc back"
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
	case len(m.choices) > 0 && !m.viewDiff:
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
			if m.menu == "Tools" {
				name = "Tool details"
				footer = "PgUp/PgDn · Esc collapse"
			}
		}
		body = pane(m.width, name, strings.Join(rows[start:min(len(rows), start+m.height-7)], "\n"), true)
	case m.help:
		help := m.helpRows()
		start := min(m.scroll, max(0, len(help)-(m.height-7)))
		body = pane(m.width, "Shortcuts", strings.Join(help[start:min(len(help), start+m.height-7)], "\n"), true)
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
	row := lipgloss.NewStyle().Background(lipgloss.Color(theme["background"])).Foreground(lipgloss.Color(theme["text"])).Width(m.width).MaxWidth(m.width).MaxHeight(1)
	return row.Render(header) + "\n" + body + "\n" + row.Height(1+m.extraRows()).MaxHeight(1+m.extraRows()).Render(footer)
}
