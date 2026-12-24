package tui

import (
	"regexp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// Use structured history, never model-written transcript markers, for tool details.
func (m Model) toolChoices() []choice {
	var items []choice
	calls := map[string]int{}
	for _, msg := range m.history {
		for _, call := range msg.Calls {
			calls[call.ID] = len(items)
			args := preview(call.Function.Arguments)
			label := []rune(strings.ReplaceAll(args, "\n", " "))
			items = append(items, choice{call.Function.Name + "\nArguments\n" + args, "+ " + call.Function.Name + "  " + string(label[:min(80, len(label))])})
		}
		if i, ok := calls[msg.CallID]; ok && msg.Role == "tool" {
			items[i].path += "\n\nResult\n" + preview(msg.Content)
			delete(calls, msg.CallID)
		}
	}
	slices.Reverse(items)
	return items
}

func preview(s string) string {
	if len(s) > 8192 {
		return strings.ToValidUTF8(s[:8192], "") + "\n[preview truncated]"
	}
	return s
}

var inline = regexp.MustCompile("`[^`]+`|\\*\\*[^*]+\\*\\*")
var syntax = regexp.MustCompile("`[^`]*`|\"(?:[^\"\\\\]|\\\\.)*\"|'[^']*'|//.*|#.*|\\b(?:package|import|func|type|class|struct|interface|const|var|let|def|return|if|else|for|range|while|switch|case|break|continue|go|defer|async|await|export|from|in|fn|pub|true|false|null|nil|None|[0-9]+)\\b")

// Wrap sanitized text before styling. A partial fence stays readable while streaming.
func (m Model) transcript(available int) []string {
	style := func(key string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(m.cfg.Theme[key]))
	}
	heading, code, muted := style("secondary").Bold(true), style("success"), style("muted")
	keyword, number := style("primary").Bold(true), style("warning")
	rows := lines(m.chat, m.chatWidth())
	end := len(rows) - min(m.scroll, max(0, len(rows)-available))
	start := max(0, end-available)
	fenced := false
	for i, row := range rows[:end] {
		prefix := ""
		if strings.HasPrefix(row, "Meaw: ") || strings.HasPrefix(row, "You: ") {
			prefix, row, _ = strings.Cut(row, " ")
			prefix += " "
			fenced = false
		}
		line := strings.TrimSpace(row)
		fence := strings.HasPrefix(line, "```")
		if fence {
			fenced = !fenced
		}
		if i >= start {
			switch {
			case fence:
				row = muted.Render(row)
			case fenced:
				row = syntax.ReplaceAllStringFunc(row, func(s string) string {
					switch s[0] {
					case '#', '/':
						return muted.Render(s)
					case '"', '\'', '`':
						return code.Render(s)
					}
					if s[0] >= '0' && s[0] <= '9' {
						return number.Render(s)
					}
					return keyword.Render(s)
				})
			case strings.HasPrefix(line, "#") && strings.HasPrefix(strings.TrimLeft(line, "#"), " "):
				row = heading.Render(strings.TrimSpace(strings.TrimLeft(line, "#")))
			case strings.HasPrefix(line, "> "):
				row = muted.Italic(true).Render(row)
			default:
				if strings.HasPrefix(row, "- ") || strings.HasPrefix(row, "* ") {
					row = "• " + row[2:]
				}
				row = inline.ReplaceAllStringFunc(row, func(s string) string {
					if s[0] == '`' {
						return code.Render(s[1 : len(s)-1])
					}
					return heading.Render(s[2 : len(s)-2])
				})
			}
			rows[i] = prefix + row
		}
	}
	return rows[start:end]
}
