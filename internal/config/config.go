// Package config is the user's preferences file. It holds defaults for new
// items, display preferences and whether the TUI checks for an Update
// only: never the database path, and nothing that changes the meaning of
// stored data.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// ErrUnknownKey is returned for a key the config file does not have.
var ErrUnknownKey = errors.New("unknown config key")

// Config is the contents of the config file. An empty field is unset.
type Config struct {
	// DefaultCurrency pre-fills the Currency of new Clients.
	DefaultCurrency string `toml:"default_currency,omitempty"`
	// DateFormat is how dates are shown: iso, dmy or mdy.
	DateFormat string `toml:"date_format,omitempty"`
	// WeekStart is the first day of the week, e.g. monday.
	WeekStart string `toml:"week_start,omitempty"`
	// TimeFormat is how times of day are shown: 24h or 12h.
	TimeFormat string `toml:"time_format,omitempty"`
	// CheckForUpdates is whether the TUI checks for an Update when it
	// opens: true or false.
	CheckForUpdates Switch `toml:"check_for_updates,omitempty"`
}

// Switch is a setting that is on or off: "true", "false", or "" when
// unset. The file holds it as a TOML bool.
type Switch string

// MarshalTOML writes s as a TOML bool.
func (s Switch) MarshalTOML() ([]byte, error) {
	return []byte(s), nil
}

// UnmarshalTOML reads s from a TOML bool, or from a string, which Load
// then checks as Set does.
func (s *Switch) UnmarshalTOML(v any) error {
	switch v := v.(type) {
	case bool:
		*s = Switch(strconv.FormatBool(v))
	case string:
		*s = Switch(v)
	default:
		return fmt.Errorf("%v is not true or false", v)
	}
	return nil
}

// key is one setting: where it lives in Config, how a typed value is checked
// and normalised, and the value written on startup when it is unset ("" for
// none).
type key struct {
	name  string
	field func(*Config) *string
	parse func(string) (string, error)
	def   string
}

var keys = []key{
	{"default_currency", func(c *Config) *string { return &c.DefaultCurrency }, service.ParseCurrency, "USD"},
	{"date_format", func(c *Config) *string { return &c.DateFormat }, oneOf("iso", "dmy", "mdy"), "iso"},
	{"week_start", func(c *Config) *string { return &c.WeekStart },
		oneOf("monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"), "monday"},
	{"time_format", func(c *Config) *string { return &c.TimeFormat }, oneOf("24h", "12h"), "24h"},
	{"check_for_updates", func(c *Config) *string { return (*string)(&c.CheckForUpdates) }, oneOf("true", "false"), "true"},
}

// dateLayouts is the time.Format layout of each date_format.
var dateLayouts = map[string]string{"iso": "2006-01-02", "dmy": "02/01/2006", "mdy": "01/02/2006"}

// DateLayout is the time.Format layout of the date_format setting, ISO
// when it is unset.
func (c Config) DateLayout() string {
	if layout, ok := dateLayouts[c.DateFormat]; ok {
		return layout
	}
	return dateLayouts["iso"]
}

// TimeLayout is the time.Format layouts a time of day is shown in: to
// the minute, and to the second.
type TimeLayout struct {
	Minute string
	Second string
	// TwelveHour is whether the layouts are on the 12-hour clock.
	TwelveHour bool
}

// timeLayouts is the layouts of each time_format.
var timeLayouts = map[string]TimeLayout{
	"24h": {Minute: "15:04", Second: "15:04:05"},
	"12h": {Minute: "3:04 PM", Second: "3:04:05 PM", TwelveHour: true},
}

// TimeLayout returns the layouts times of day are shown in, from the
// time_format setting, a 24-hour clock when it is unset.
func (c Config) TimeLayout() TimeLayout {
	if layout, ok := timeLayouts[c.TimeFormat]; ok {
		return layout
	}
	return timeLayouts["24h"]
}

// FirstWeekday is the first day of the week, from the week_start setting,
// Monday when it is unset.
func (c Config) FirstWeekday() time.Weekday {
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.EqualFold(d.String(), c.WeekStart) {
			return d
		}
	}
	return time.Monday
}

// UpdateChecks is whether the TUI checks for an Update when it opens,
// from the check_for_updates setting, on unless it is false.
func (c Config) UpdateChecks() bool {
	return c.CheckForUpdates != "false"
}

// Keys lists the setting names, in file order.
func Keys() []string {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.name
	}
	return names
}

func oneOf(allowed ...string) func(string) (string, error) {
	return func(v string) (string, error) {
		v = strings.ToLower(strings.TrimSpace(v))
		if !slices.Contains(allowed, v) {
			return "", fmt.Errorf("%q is not one of: %s", v, strings.Join(allowed, ", "))
		}
		return v, nil
	}
}

func lookup(name string) (key, error) {
	for _, k := range keys {
		if k.name == name {
			return k, nil
		}
	}
	return key{}, fmt.Errorf("%w %q (known keys: %s)", ErrUnknownKey, name, strings.Join(Keys(), ", "))
}

// Get returns the value of the setting name, or "" when it is unset.
func (c *Config) Get(name string) (string, error) {
	k, err := lookup(name)
	if err != nil {
		return "", err
	}
	return *k.field(c), nil
}

// Set validates value and stores its normalised form under name.
func (c *Config) Set(name, value string) error {
	k, err := lookup(name)
	if err != nil {
		return err
	}
	v, err := k.parse(value)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", name, err)
	}
	*k.field(c) = v
	return nil
}

// FillDefaults sets every unset setting that has a default and reports
// whether anything changed. Settings already set are kept.
func (c *Config) FillDefaults() bool {
	changed := false
	for _, k := range keys {
		if f := k.field(c); *f == "" && k.def != "" {
			*f = k.def
			changed = true
		}
	}
	return changed
}

// Load reads the config file at path. A missing file is an empty Config.
// Values are checked and normalised as Set does, since the file may have
// been edited by hand; an empty value counts as unset.
func Load(path string) (Config, error) {
	var c Config
	if _, err := toml.DecodeFile(path, &c); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	for _, k := range keys {
		if v := *k.field(&c); v != "" {
			if err := c.Set(k.name, v); err != nil {
				return Config{}, fmt.Errorf("read config %s: %w", path, err)
			}
		}
	}
	return c, nil
}

// Save writes c to path, creating its directory if needed. The file is
// replaced atomically, so a failed write never leaves it half-written.
func Save(path string, c Config) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := writeAtomic(dir, path, buf.Bytes()); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// writeAtomic writes data to a temp file in dir and renames it over path.
func writeAtomic(dir, path string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
