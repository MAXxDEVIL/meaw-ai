package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/tui"
)

func main() {
	if _, err := tea.NewProgram(tui.Model{}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "meaw:", err)
		os.Exit(1)
	}
}
