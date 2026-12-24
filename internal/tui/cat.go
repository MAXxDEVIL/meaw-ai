package tui

import (
	"math/rand/v2"
	"strings"

	"github.com/MAXxDEVIL/meaw-ai/internal/agent"
)

type cat struct {
	activity             agent.Activity
	frame, blink, twitch int
}

func (c *cat) advance() {
	c.frame++
	if c.frame > c.blink {
		c.blink = c.frame + 12 + rand.IntN(25)
	}
	if c.frame > c.twitch+1 {
		c.twitch = c.frame + 6 + rand.IntN(22)
	}
}

func (c cat) draw(compact bool) string {
	f := c.frame
	ears := `/\_/\`
	if f == c.twitch || f == c.twitch+1 {
		ears = `/\_/>`
		if c.twitch%2 == 0 {
			ears = `<\_/\`
		}
	}
	eyes := [...]string{" •.• ", " •.• ", "•.•  ", " •.• ", "  •.•", "  •.•"}[f/5%6]
	paws := " (ᵕ ᵕ) "
	if f/7%2 == 1 {
		paws = "( ᵕ ᵕ )"
	}
	label := "Thinking"
	if c.activity == agent.Working {
		label, eyes = "Working", " ò.ó "
		paws = [...]string{" (o ᵕ) ", " (ᵕ ᵕ) ", " (ᵕ o) ", " (ᵕ ᵕ) "}[f/2%4]
	}
	if f == c.blink {
		eyes = " -.- "
	}
	tail := [...]string{"╰─╯", "╰─╯", "╰──", "╰─╮", "╰─╮", "╰──"}[f/2%6]
	dots := strings.Repeat(".", 1+f/3%3)
	if compact {
		return "(" + eyes + ")" + tail + " " + label + dots
	}
	lean := " "
	switch f / 5 % 6 {
	case 2:
		lean = ""
	case 4:
		lean = "  "
	}
	return " " + lean + ears + "\n (" + eyes + ")     " + label + dots + "\n " + paws + tail
}

func (m Model) showCat() bool {
	return m.events != nil && (m.cat.activity == agent.Thinking || m.cat.activity == agent.Working) &&
		m.pending.Plan == nil && m.pending.Approval == nil
}
