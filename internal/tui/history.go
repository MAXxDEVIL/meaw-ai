package tui

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
	"github.com/MAXxDEVIL/meaw-ai/internal/llm"
)

type journal struct {
	path                string
	size                int64
	chatLen, historyLen int
	diffs               []string
}

type choice struct{ path, label string }

type entry struct {
	Profile, Endpoint, Chat string
	Model, Provider         string
	Messages                []llm.Message
	Tokens                  int
	LastUsage               int `json:",omitempty"`
	Tasks                   []string
	Done                    map[int]bool
	Planning                bool
	Diffs                   []string
}

func workspaceDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".meaw", "sessions", fmt.Sprintf("%x", sha256.Sum256([]byte(cwd)))), nil
}

func (m *Model) record() {
	if err := m.appendEntry(); err != nil {
		m.chat += "\nSession save failed: " + err.Error()
	}
}

func (m *Model) appendEntry() error {
	j := &m.log
	if j.path == "" {
		dir, err := workspaceDir()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		j.path = filepath.Join(dir, time.Now().Format("20060102-150405")+"-"+rand.Text()+".jsonl")
	}
	e := entry{Profile: m.cfg.Default, Endpoint: m.profile().BaseURL, Model: m.profile().Model, Provider: m.profile().Provider,
		Chat: m.chat[j.chatLen:], Messages: m.history[j.historyLen:], Tokens: m.tokens, LastUsage: m.lastUsage,
		Tasks: m.tasks, Done: m.done, Planning: m.planning, Diffs: j.diffs}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(j.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() != j.size {
		return errors.New("session changed elsewhere")
	}
	n, err := f.Write(append(data, '\n'))
	if err != nil {
		return err
	}
	j.size += int64(n)
	j.chatLen, j.historyLen = len(m.chat), len(m.history)
	j.diffs = nil
	return f.Sync()
}

func (m *Model) sessions(ctx context.Context) {
	dir, err := workspaceDir()
	if err != nil {
		m.chat += "\n" + err.Error()
		return
	}
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		m.chat += "\n" + err.Error()
		return
	}
	m.choices = nil
	m.choice = 0
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		if f.Type().IsRegular() && strings.HasSuffix(f.Name(), ".jsonl") {
			path := filepath.Join(dir, f.Name())
			label := strings.TrimSuffix(f.Name(), ".jsonl")
			file, err := os.Open(path)
			if err == nil {
				var first entry
				if json.NewDecoder(io.LimitReader(file, 1<<20)).Decode(&first) == nil {
					preview, _, _ := strings.Cut(strings.TrimSpace(first.Chat), "\n")
					date := label[:min(len(label), 15)]
					label = date + "  " + first.Profile + "  " + preview
				}
				_ = file.Close()
			}
			m.choices = append(m.choices, choice{path, label})
		}
	}
	slices.Reverse(m.choices)
	if len(m.choices) == 0 {
		m.chat += "\nNo saved sessions in this workspace."
	}
}

func (m *Model) resume(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	reader := bufio.NewReader(f)
	var chat strings.Builder
	var history []llm.Message
	var last entry
	var diffs []string
	var size int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := reader.ReadBytes('\n')
		if err == io.EOF {
			if len(data) > 0 {
				return errors.New("incomplete session; original preserved")
			}
			break
		}
		if err != nil {
			return err
		}
		var e entry
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		p, ok := m.cfg.Profiles[e.Profile]
		if !ok || p.BaseURL != e.Endpoint || (e.Provider != "" && e.Provider != p.Provider) || (size != 0 && e.Profile != last.Profile) {
			return errors.New("original profile or endpoint unavailable")
		}
		chat.WriteString(e.Chat)
		history = append(history, e.Messages...)
		diffs = append(diffs, e.Diffs...)
		last = e
		size += int64(len(data))
	}
	if size == 0 {
		return errors.New("empty session")
	}
	m.cfg.Default = last.Profile
	m.override = last.Model
	m.chat, m.history, m.tokens = chat.String(), history, last.Tokens
	m.lastUsage = last.LastUsage
	m.tasks, m.done, m.planning = last.Tasks, last.Done, last.Planning
	m.session = &agent.Session{}
	m.log = journal{path: path, size: size, chatLen: len(m.chat), historyLen: len(history)}
	m.diffs = diffs
	m.scroll, m.planScroll = 0, 0
	return nil
}

func (m Model) picker() string {
	h := m.height - 7
	start := max(0, m.choice-h+1)
	var rows []string
	for i := start; i < min(len(m.choices), start+h); i++ {
		mark := "  "
		if i == m.choice {
			mark = "> "
		}
		name := m.choices[i].label
		rows = append(rows, lipgloss.NewStyle().MaxWidth(m.width-4).MaxHeight(1).Render(mark+safe(name)))
	}
	return strings.Join(rows, "\n")
}

func (m Model) export() (string, error) {
	dir, err := workspaceDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "chat-*.md")
	if err != nil {
		return "", err
	}
	// Indented Markdown prevents provider output from embedding remote media.
	_, err = fmt.Fprintln(f, "# Meaw transcript\n\n    "+strings.ReplaceAll(safe(m.chat), "\n", "\n    "))
	closeErr := f.Close()
	return f.Name(), errors.Join(err, closeErr)
}
