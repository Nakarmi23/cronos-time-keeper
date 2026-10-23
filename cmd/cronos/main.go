package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/cli"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

func main() {
	dbPath, err := service.DefaultPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cronos: %v\n", err)
		os.Exit(1)
	}
	configPath, err := config.DefaultPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cronos: %v\n", err)
		os.Exit(1)
	}

	os.Exit(cli.Run(os.Args[1:], cli.Env{
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		DBPath:     dbPath,
		ConfigPath: configPath,
		RunTUI:     runTUI,
	}))
}

func runTUI(*service.Service) error {
	_, err := tea.NewProgram(ui.New()).Run()
	return err
}
