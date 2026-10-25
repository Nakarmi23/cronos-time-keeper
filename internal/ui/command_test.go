package ui_test

import (
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
)

// command opens the command line, types line into it and runs it.
func (u *tui) command(line string) *tui {
	u.t.Helper()
	return u.press(":").typeText(line).press("enter")
}

// savedSetting is the setting name as saved in the config file.
func (u *tui) savedSetting(name string) string {
	u.t.Helper()
	cfg, err := config.Load(u.configPath)
	if err != nil {
		u.t.Fatalf("Load: %v", err)
	}
	v, err := cfg.Get(name)
	if err != nil {
		u.t.Fatalf("Get(%q): %v", name, err)
	}
	return v
}

func TestColonOpensTheCommandLineInTheHintBar(t *testing.T) {
	u := start(t, newService(t))

	u.press(":")

	u.assertHintBar("COMMAND", ":")
	u.assertHintBarHides("NORMAL", "? help")
	u.typeText("set")
	u.assertHintBar(":set")
}

func TestQAndQuitQuit(t *testing.T) {
	for _, line := range []string{"q", "quit"} {
		if u := start(t, newService(t)).command(line); !u.quit() {
			t.Errorf(":%s did not quit", line)
		}
	}
}

func TestTypingQInTheCommandLineDoesNotQuit(t *testing.T) {
	u := start(t, newService(t)).press(":", "q")

	if u.quit() {
		t.Error("typing q in the command line quit the TUI")
	}
	u.assertHintBar(":q")
}

func TestSetSavesTheSettingAndNewClientsUseIt(t *testing.T) {
	u := start(t, newService(t))

	u.command("set default_currency npr")

	if got := u.savedSetting("default_currency"); got != "NPR" {
		t.Errorf("saved default_currency = %q, want NPR", got)
	}
	u.assertHintBar("NORMAL")
	u.assertShows("Set default_currency to NPR.")
	u.press("n").typeText("Acme")
	u.assertShows("Add client", "NPR")
	u.assertHides("EUR")
}

func TestSetChangesTheCurrencyOfNewPersonalProjects(t *testing.T) {
	u := start(t, newService(t))

	u.command("set default_currency NPR").press("2", "n").typeText("My Blog")

	u.assertShows("Add project", "NPR")
	u.assertHides("EUR")
}

func TestSetKeepsTheOtherSettingsInTheFile(t *testing.T) {
	u := start(t, newService(t))
	// Set by hand while the TUI runs, so only the file has them.
	if err := config.Save(u.configPath, config.Config{DefaultCurrency: "EUR", DateFormat: "dmy", WeekStart: "sunday"}); err != nil {
		t.Fatal(err)
	}

	u.command("set default_currency NPR")

	for name, want := range map[string]string{"date_format": "dmy", "week_start": "sunday"} {
		if got := u.savedSetting(name); got != want {
			t.Errorf("saved %s = %q, want %q", name, got, want)
		}
	}
}

func TestABadCommandShowsAnErrorAndStaysInTheCommandLine(t *testing.T) {
	for line, want := range map[string]string{
		"frobnicate":                "unknown command",
		"set colour blue":           `unknown config key "colour"`,
		"set default_currency cash": "invalid default_currency",
		"set default_currency":      "usage: set <key> <value>",
	} {
		u := start(t, newService(t)).command(line)

		u.assertHintBar("COMMAND", ":"+line, want)
		if u.quit() {
			t.Errorf(":%s quit the TUI", line)
		}
		if got := u.savedSetting("default_currency"); got != "" {
			t.Errorf(":%s saved default_currency = %q, want it unset", line, got)
		}

		// The line is kept to fix, and the error goes once it is changed.
		u.press("backspace")
		u.assertHintBarHides(want)
		u.assertHintBar("COMMAND")
	}
}

func TestFixingAnInvalidValueSavesIt(t *testing.T) {
	u := start(t, newService(t)).command("set default_currency cash")

	u.press("backspace", "backspace", "backspace", "backspace").typeText("NPR").press("enter")

	if got := u.savedSetting("default_currency"); got != "NPR" {
		t.Errorf("saved default_currency = %q, want NPR", got)
	}
	u.assertHintBar("NORMAL")
}

func TestEscCancelsTheCommandLine(t *testing.T) {
	u := start(t, newService(t)).press(":").typeText("set default_currency NPR").press("esc")

	u.assertHintBar("NORMAL")
	if u.quit() {
		t.Error("esc in the command line quit the TUI")
	}
	if got := u.savedSetting("default_currency"); got != "" {
		t.Errorf("saved default_currency = %q after esc, want it unset", got)
	}

	u.press(":")
	u.assertHintBarHides("default_currency")
}

func TestEnterOnAnEmptyCommandLineClosesIt(t *testing.T) {
	u := start(t, newService(t)).command("")

	u.assertHintBar("NORMAL")
	if u.quit() {
		t.Error("an empty command quit the TUI")
	}
}

func TestColonIsTextWhileTyping(t *testing.T) {
	u := start(t, newService(t)).press("/", ":")

	u.assertHintBar("FILTER")
	u.assertShows("/:")
}
