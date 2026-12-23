package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/MAXxDEVIL/meaw-ai/internal/tui"
)

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the Meaw version and exit")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: meaw [--version]\nStart Meaw in the current project. Type /help for commands.")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *showVersion {
		fmt.Println("meaw", version)
		return
	}
	cfg, err := config.Load()
	if err == nil {
		_, err = tea.NewProgram(tui.New(cfg)).Run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "meaw:", err)
		os.Exit(1)
	}
}
