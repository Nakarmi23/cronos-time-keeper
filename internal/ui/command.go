package ui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
)

// commandLine is the line typed after :, in the hint bar. Like the CLI, a
// command is a verb and then its arguments. The root model sends it every
// key until it is run or cancelled.
type commandLine struct {
	input textinput.Model
	err   string // why the last run failed, until the line is changed
}

func newCommandLine() (commandLine, tea.Cmd) {
	input := textinput.New()
	input.Prompt = ":"
	return commandLine{input: input}, input.Focus()
}

// View is the line as typed, followed by any error.
func (c commandLine) View() string {
	if c.err == "" {
		return c.input.View()
	}
	return c.input.View() + "  " + errorStyle.Render(c.err)
}

// command runs one verb with the arguments typed after it, failing with
// an error to show in the command line.
type command func(m *Model, args []string) (tea.Cmd, error)

var commands = map[string]command{
	"q":    quitCommand,
	"quit": quitCommand,
	"set":  setCommand,
}

func quitCommand(*Model, []string) (tea.Cmd, error) {
	return tea.Quit, nil
}

// setCommand changes a setting in the config file as `cronos config set`
// does, and uses it for the rest of the session.
func setCommand(m *Model, args []string) (tea.Cmd, error) {
	if len(args) != 2 {
		return nil, errors.New("usage: set <key> <value>")
	}
	name, value := args[0], args[1]
	// The file is read again, so settings changed in it by hand are kept.
	cfg, err := config.Load(m.configPath)
	if err != nil {
		return nil, err
	}
	if err := cfg.Set(name, value); err != nil {
		return nil, err
	}
	if err := config.Save(m.configPath, cfg); err != nil {
		return nil, err
	}
	// Neither can fail: name is known, and value was checked by Set.
	value, _ = cfg.Get(name)
	_ = m.cfg.Set(name, value)
	m.applyConfig()
	m.messages = append(m.messages, message{fmt.Sprintf("Set %s to %s.", name, value), messageInfo})
	return nil, nil
}

// updateCommand passes a key to the open command line: esc closes it,
// enter runs it, and anything else edits it.
func (m Model) updateCommand(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	c := *m.command
	switch {
	case key.Matches(msg, keys.cancelCommand):
		m.command = nil
		return m, nil
	case key.Matches(msg, keys.runCommand):
		return m.runCommand()
	}
	before := c.input.Value()
	var cmd tea.Cmd
	c.input, cmd = c.input.Update(msg)
	if c.input.Value() != before {
		c.err = ""
	}
	m.command = &c
	return m, cmd
}

// runCommand runs the command line and closes it, or keeps it open with
// the error when it fails, to fix. An empty line just closes it.
func (m Model) runCommand() (Model, tea.Cmd) {
	fields := strings.Fields(m.command.input.Value())
	if len(fields) == 0 {
		m.command = nil
		return m, nil
	}
	run, ok := commands[fields[0]]
	if !ok {
		return m.failCommand(fmt.Sprintf("unknown command %q (known commands: %s)",
			fields[0], strings.Join(slices.Sorted(maps.Keys(commands)), ", ")))
	}
	cmd, err := run(&m, fields[1:])
	if err != nil {
		return m.failCommand(err.Error())
	}
	m.command = nil
	return m, cmd
}

// failCommand keeps the command line open, showing why it failed, and
// keeps why in the history as an error, which the command line has already shown, so it
// opens no alert.
func (m Model) failCommand(why string) (Model, tea.Cmd) {
	m.history.add(m.now(), []message{{why, messageError}})
	c := *m.command
	c.err = why
	m.command = &c
	return m, nil
}
