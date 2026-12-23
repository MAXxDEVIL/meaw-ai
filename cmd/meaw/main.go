package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/MAXxDEVIL/meaw-ai/internal/tui"
)

func main() {
	cfg, err := config.Load()
	if err == nil {
		_, err = tea.NewProgram(tui.New(cfg)).Run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "meaw:", err)
		os.Exit(1)
	}
}
