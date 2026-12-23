package tui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
)

type buffer struct {
	path, original, status string
	rows                   []string
	row, col, top          int
	searching, discard     bool
	query                  string
}

func (m *Model) open(path string) {
	if path == "" {
		m.chat += "\nUse /open relative/path"
		return
	}
	text, err := agent.OpenText(path)
	if err != nil {
		m.chat += "\nOpen: " + err.Error()
		return
	}
	m.buf = &buffer{path: path, original: text, rows: strings.Split(text, "\n")}
}

func (b *buffer) value() string { return strings.Join(b.rows, "\n") }
func (b *buffer) dirty() bool   { return b.original != b.value() }
func (b *buffer) line() []rune  { return []rune(strings.TrimSuffix(b.rows[b.row], "\r")) }

func (b *buffer) find(next bool) {
	if b.query == "" {
		return
	}
	for i := 0; i <= len(b.rows); i++ {
		n := (b.row + i) % len(b.rows)
		line := []rune(b.rows[n])
		start := 0
		if i == 0 {
			start = b.col
			if next {
				start = min(start+1, len(line))
			}
		}
		if at := strings.Index(string(line[start:]), b.query); at >= 0 {
			b.row = n
			b.col = start + len([]rune(string(line[start:])[:at]))
			b.status = "Found · F3 next"
			return
		}
	}
	b.status = "No match"
}

func (b *buffer) insert(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text)
	crlf := strings.Contains(b.original, "\r\n")
	size := len(text) + len(b.value())
	if crlf {
		size += strings.Count(text, "\n")
	}
	if size > 64<<10 {
		b.status = "64 KiB limit"
		return
	}
	line := []rune(b.rows[b.row])
	parts := strings.Split(text, "\n")
	last := len(parts) - 1
	if last > 0 && crlf {
		for i := range last {
			parts[i] += "\r"
		}
	}
	parts[0] = string(line[:b.col]) + parts[0]
	end := len([]rune(parts[last]))
	parts[last] += string(line[b.col:])
	b.rows = slices.Replace(b.rows, b.row, b.row+1, parts...)
	b.row += last
	b.col = end
}

func (b *buffer) join(n int) {
	b.rows[n] = strings.TrimSuffix(b.rows[n], "\r") + b.rows[n+1]
	b.rows = slices.Delete(b.rows, n+1, n+2)
}

func (m *Model) edit(k tea.KeyPressMsg) {
	b := m.buf
	key := k.String()
	b.status = ""
	if b.discard {
		b.discard = false
		if key == "y" {
			m.buf = nil
		}
		return
	}
	if b.searching {
		switch key {
		case "esc":
			b.searching = false
		case "enter":
			b.searching = false
			b.find(false)
		case "backspace":
			r := []rune(b.query)
			if len(r) > 0 {
				b.query = string(r[:len(r)-1])
			}
		default:
			b.query += k.Text
		}
		return
	}
	line := b.line()
	step := max(1, m.height-8)
	switch key {
	case "esc", "ctrl+b":
		if b.dirty() {
			b.discard = true
		} else {
			m.buf = nil
		}
		return
	case "ctrl+s":
		text := b.value()
		if err := m.session.SaveText(b.path, b.original, text); err != nil {
			b.status = err.Error()
			return
		}
		if b.dirty() {
			b.original = text
			m.chat += "\nSaved " + b.path
			m.record()
		}
		b.status = "Saved"
	case "ctrl+f":
		b.searching = true
		b.query = ""
	case "f3":
		b.find(true)
	case "home":
		b.col = 0
	case "end":
		b.col = len(line)
	case "up":
		b.row = max(0, b.row-1)
	case "down":
		b.row = min(len(b.rows)-1, b.row+1)
	case "pgup":
		b.row = max(0, b.row-step)
	case "pgdown":
		b.row = min(len(b.rows)-1, b.row+step)
	case "left":
		if b.col > 0 {
			b.col--
		} else if b.row > 0 {
			b.row--
			b.col = len(b.line())
		}
	case "right":
		if b.col < len(line) {
			b.col++
		} else if b.row+1 < len(b.rows) {
			b.row++
			b.col = 0
		}
	case "backspace":
		if b.col > 0 {
			b.col--
			b.rows[b.row] = string(slices.Delete([]rune(b.rows[b.row]), b.col, b.col+1))
		} else if b.row > 0 {
			b.row--
			b.col = len(b.line())
			b.join(b.row)
		}
	case "delete":
		if b.col < len(line) {
			b.rows[b.row] = string(slices.Delete([]rune(b.rows[b.row]), b.col, b.col+1))
		} else if b.row+1 < len(b.rows) {
			b.join(b.row)
		}
	case "enter":
		b.insert("\n")
	case "tab":
		b.insert("\t")
	default:
		if k.Text != "" {
			b.insert(k.Text)
		}
	}
	b.col = min(b.col, len(b.line()))
}

func displayLine(s string) string {
	return safe(strings.ReplaceAll(strings.TrimSuffix(s, "\r"), "\t", "    "))
}

func (b *buffer) view(width, height int) (string, string, string) {
	b.top = max(0, min(b.top, b.row), b.row-height+1)
	label := fmt.Sprintf("%d:%d ", b.row+1, b.col+1)
	if b.dirty() {
		label += "* "
	}
	label += safe(b.path)
	crop := lipgloss.NewStyle().MaxWidth(width).MaxHeight(1)
	var rows []string
	for n := b.top; n < min(len(b.rows), b.top+height); n++ {
		text := displayLine(b.rows[n])
		if n == b.row {
			r := b.line()
			left := displayLine(string(r[:b.col]))
			right := displayLine(string(r[b.col:]))
			if lipgloss.Width(left) > width-2 {
				start := len(left)
				used := 0
				for start > 0 {
					ch, size := utf8.DecodeLastRuneInString(left[:start])
					used += lipgloss.Width(string(ch))
					if used > width-3 {
						break
					}
					start -= size
				}
				left = "‹" + left[start:]
			}
			if right == "" {
				right = " "
			}
			_, size := utf8.DecodeRuneInString(right)
			text = left + lipgloss.NewStyle().Reverse(true).Render(right[:size]) + right[size:]
		}
		rows = append(rows, crop.Render(text))
	}
	footer := "Ctrl+S save  Ctrl+F find  Esc close"
	if b.status != "" {
		footer = safe(b.status)
	}
	if b.searching {
		footer = "Find: " + safe(b.query)
	}
	if b.discard {
		footer = "Discard unsaved changes? y/n"
	}
	return lipgloss.NewStyle().MaxWidth(width - 2).MaxHeight(1).Render(label), strings.Join(rows, "\n"), footer
}
