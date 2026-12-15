package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
)

func TestDateLayout(t *testing.T) {
	tests := []struct {
		format string
		want   string
	}{
		{"", "2006-01-02"},
		{"iso", "2006-01-02"},
		{"dmy", "02/01/2006"},
		{"mdy", "01/02/2006"},
	}
	for _, tt := range tests {
		t.Run("date_format="+tt.format, func(t *testing.T) {
			c := config.Config{DateFormat: tt.format}
			if got := c.DateLayout(); got != tt.want {
				t.Errorf("DateLayout() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTimeLayout(t *testing.T) {
	tests := []struct {
		format string
		want   config.TimeLayout
	}{
		{"", config.TimeLayout{Minute: "15:04", Second: "15:04:05"}},
		{"24h", config.TimeLayout{Minute: "15:04", Second: "15:04:05"}},
		{"12h", config.TimeLayout{Minute: "3:04 PM", Second: "3:04:05 PM", TwelveHour: true}},
	}
	for _, tt := range tests {
		t.Run("time_format="+tt.format, func(t *testing.T) {
			c := config.Config{TimeFormat: tt.format}
			if got := c.TimeLayout(); got != tt.want {
				t.Errorf("TimeLayout() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestFirstWeekday(t *testing.T) {
	tests := []struct {
		weekStart string
		want      time.Weekday
	}{
		{"", time.Monday},
		{"monday", time.Monday},
		{"tuesday", time.Tuesday},
		{"wednesday", time.Wednesday},
		{"thursday", time.Thursday},
		{"friday", time.Friday},
		{"saturday", time.Saturday},
		{"sunday", time.Sunday},
	}
	for _, tt := range tests {
		t.Run("week_start="+tt.weekStart, func(t *testing.T) {
			c := config.Config{WeekStart: tt.weekStart}
			if got := c.FirstWeekday(); got != tt.want {
				t.Errorf("FirstWeekday() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKeysListsEverySettingInFileOrder(t *testing.T) {
	want := []string{"default_currency", "date_format", "week_start", "time_format", "check_for_updates"}
	if got := config.Keys(); !slices.Equal(got, want) {
		t.Errorf("Keys() = %v, want %v", got, want)
	}
}

func TestSetThenGetRoundTripsEachKey(t *testing.T) {
	tests := []struct{ key, value string }{
		{"default_currency", "EUR"},
		{"date_format", "dmy"},
		{"week_start", "sunday"},
		{"time_format", "12h"},
		{"check_for_updates", "false"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			var c config.Config
			if err := c.Set(tt.key, tt.value); err != nil {
				t.Fatalf("Set(%q, %q): %v", tt.key, tt.value, err)
			}
			got, err := c.Get(tt.key)
			if err != nil {
				t.Fatalf("Get(%q): %v", tt.key, err)
			}
			if got != tt.value {
				t.Errorf("Get(%q) = %q, want %q", tt.key, got, tt.value)
			}
		})
	}
}

func TestGetUnsetKeyIsEmpty(t *testing.T) {
	var c config.Config
	for _, key := range config.Keys() {
		got, err := c.Get(key)
		if err != nil {
			t.Errorf("Get(%q): %v", key, err)
		} else if got != "" {
			t.Errorf("Get(%q) on an empty config = %q, want \"\"", key, got)
		}
	}
}

func TestSetNormalisesValues(t *testing.T) {
	tests := []struct{ key, value, want string }{
		{"default_currency", "eur", "EUR"},
		{"default_currency", "  gbp ", "GBP"},
		{"date_format", "DMY", "dmy"},
		{"week_start", " Sunday ", "sunday"},
		{"time_format", "12H", "12h"},
		{"check_for_updates", " FALSE ", "false"},
		{"check_for_updates", "True", "true"},
	}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			var c config.Config
			if err := c.Set(tt.key, tt.value); err != nil {
				t.Fatalf("Set: %v", err)
			}
			got, err := c.Get(tt.key)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if got != tt.want {
				t.Errorf("stored %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUnknownKeyIsRejected(t *testing.T) {
	c := config.Config{DefaultCurrency: "USD"}
	if _, err := c.Get("colour"); !errors.Is(err, config.ErrUnknownKey) {
		t.Errorf("Get(unknown) error = %v, want ErrUnknownKey", err)
	}
	if err := c.Set("colour", "red"); !errors.Is(err, config.ErrUnknownKey) {
		t.Errorf("Set(unknown) error = %v, want ErrUnknownKey", err)
	}
	if c != (config.Config{DefaultCurrency: "USD"}) {
		t.Errorf("config changed after a rejected Set: %+v", c)
	}
}

func TestInvalidValueIsRejectedAndLeavesConfigUnchanged(t *testing.T) {
	tests := []struct{ key, value string }{
		{"default_currency", "XYZ1"},
		{"default_currency", ""},
		{"date_format", "ymd"},
		{"week_start", "someday"},
		{"time_format", "36h"},
		{"check_for_updates", "maybe"},
	}
	before := config.Config{DefaultCurrency: "USD", DateFormat: "iso", WeekStart: "monday", TimeFormat: "24h", CheckForUpdates: "true"}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			c := before
			if err := c.Set(tt.key, tt.value); err == nil {
				t.Error("Set succeeded, want an error")
			}
			if c != before {
				t.Errorf("Set changed the config to %+v", c)
			}
		})
	}
}

func TestFillDefaultsSetsOnlyUnsetSettings(t *testing.T) {
	c := config.Config{DefaultCurrency: "EUR", TimeFormat: "12h"}
	if !c.FillDefaults() {
		t.Error("FillDefaults() = false, want true when settings were unset")
	}
	want := config.Config{DefaultCurrency: "EUR", DateFormat: "iso", WeekStart: "monday", TimeFormat: "12h", CheckForUpdates: "true"}
	if c != want {
		t.Errorf("after FillDefaults() config = %+v, want %+v", c, want)
	}
}

func TestFillDefaultsOnEmptyConfig(t *testing.T) {
	var c config.Config
	if !c.FillDefaults() {
		t.Error("FillDefaults() = false, want true on an empty config")
	}
	want := config.Config{DefaultCurrency: "USD", DateFormat: "iso", WeekStart: "monday", TimeFormat: "24h", CheckForUpdates: "true"}
	if c != want {
		t.Errorf("after FillDefaults() config = %+v, want %+v", c, want)
	}
}

func TestFillDefaultsReportsNoChangeWhenAllSet(t *testing.T) {
	full := config.Config{DefaultCurrency: "JPY", DateFormat: "mdy", WeekStart: "sunday", TimeFormat: "12h", CheckForUpdates: "false"}
	c := full
	if c.FillDefaults() {
		t.Error("FillDefaults() = true, want false when every setting is set")
	}
	if c != full {
		t.Errorf("FillDefaults() changed a full config to %+v", c)
	}
}

// configPath is a config file path in a fresh, empty temp folder.
func configPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "config.toml")
}

// writeConfig writes content to a config file in a fresh temp folder and
// returns its path.
func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := configPath(t)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// mustLoad loads the config file at path, failing the test on an error.
func mustLoad(t *testing.T, path string) config.Config {
	t.Helper()
	c, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return c
}

// folderNames lists the names of the entries in dir.
func folderNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

func TestLoadMissingFileIsEmptyConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "config.toml")
	if c := mustLoad(t, path); c != (config.Config{}) {
		t.Errorf("Load(missing) = %+v, want an empty config", c)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load(missing) created the file: stat error = %v", err)
	}
}

func TestLoadReadsEverySetting(t *testing.T) {
	path := writeConfig(t, `default_currency = "JPY"
date_format = "mdy"
week_start = "sunday"
time_format = "12h"
check_for_updates = false
`)
	want := config.Config{DefaultCurrency: "JPY", DateFormat: "mdy", WeekStart: "sunday", TimeFormat: "12h", CheckForUpdates: "false"}
	if c := mustLoad(t, path); c != want {
		t.Errorf("Load = %+v, want %+v", c, want)
	}
}

func TestLoadInvalidTOMLFails(t *testing.T) {
	path := writeConfig(t, "default_currency = \"USD\nthis is not toml\n")
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("Load(invalid TOML) succeeded, want an error")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("Load error %q does not name the file %q", err, path)
	}
}

func TestLoadNormalisesHandWrittenValues(t *testing.T) {
	path := writeConfig(t, `default_currency = " eur "
date_format = "DMY"
week_start = "Sunday"
time_format = "12H"
`)
	want := config.Config{DefaultCurrency: "EUR", DateFormat: "dmy", WeekStart: "sunday", TimeFormat: "12h"}
	if c := mustLoad(t, path); c != want {
		t.Errorf("Load = %+v, want %+v", c, want)
	}
}

func TestLoadEmptyValueIsUnset(t *testing.T) {
	path := writeConfig(t, `default_currency = ""
date_format = "dmy"
`)
	if c, want := mustLoad(t, path), (config.Config{DateFormat: "dmy"}); c != want {
		t.Errorf("Load = %+v, want %+v", c, want)
	}
}

func TestLoadRejectsInvalidHandWrittenValues(t *testing.T) {
	tests := []struct{ key, value string }{
		{"default_currency", "dollars"},
		{"date_format", "ymd"},
		{"week_start", "someday"},
		{"time_format", "36h"},
		{"check_for_updates", "sometimes"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			path := writeConfig(t, tt.key+" = \""+tt.value+"\"\n")
			c, err := config.Load(path)
			if err == nil {
				t.Fatalf("Load succeeded with %+v, want an error", c)
			}
			for _, part := range []string{path, tt.key} {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("Load error %q does not mention %q", err, part)
				}
			}
		})
	}
}

func TestSaveThenLoadRoundTrips(t *testing.T) {
	path := configPath(t)
	want := config.Config{DefaultCurrency: "EUR", DateFormat: "dmy", WeekStart: "sunday", TimeFormat: "12h", CheckForUpdates: "false"}
	if err := config.Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := mustLoad(t, path); got != want {
		t.Errorf("Load after Save = %+v, want %+v", got, want)
	}
}

func TestSaveOmitsUnsetSettings(t *testing.T) {
	path := configPath(t)
	if err := config.Save(path, config.Config{DateFormat: "mdy"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range config.Keys() {
		if key != "date_format" && strings.Contains(string(data), key) {
			t.Errorf("saved file writes unset %s:\n%s", key, data)
		}
	}
}

func TestSaveCreatesMissingFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "config.toml")
	want := config.Config{TimeFormat: "24h"}
	if err := config.Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := mustLoad(t, path); got != want {
		t.Errorf("Load after Save = %+v, want %+v", got, want)
	}
}

func TestSaveReplacesExistingFile(t *testing.T) {
	path := writeConfig(t, `date_format = "dmy"
week_start = "sunday"
`)
	want := config.Config{DateFormat: "mdy"}
	if err := config.Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := mustLoad(t, path); got != want {
		t.Errorf("Load after Save = %+v, want %+v", got, want)
	}
}

func TestSaveLeavesNoTempFileOnSuccess(t *testing.T) {
	path := configPath(t)
	if err := config.Save(path, config.Config{DateFormat: "iso"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, want := folderNames(t, filepath.Dir(path)), []string{"config.toml"}; !slices.Equal(got, want) {
		t.Errorf("folder holds %v after a successful Save, want %v", got, want)
	}
}

func TestSaveLeavesNoTempFileOnFailure(t *testing.T) {
	// A non-empty folder where the file should be lets Save write its temp
	// file, then makes the final rename over it fail.
	path := configPath(t)
	if err := os.MkdirAll(filepath.Join(path, "keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := config.Save(path, config.Config{DateFormat: "iso"})
	if err == nil {
		t.Fatal("Save over a folder succeeded, want an error")
	}
	var linkErr *os.LinkError
	if !errors.As(err, &linkErr) || linkErr.Op != "rename" {
		t.Fatalf("Save error = %v, want it to fail at the rename, after writing the temp file", err)
	}
	if got, want := folderNames(t, filepath.Dir(path)), []string{"config.toml"}; !slices.Equal(got, want) {
		t.Errorf("folder holds %v after a failed Save, want %v", got, want)
	}
}

func TestSaveWritesFileWithMode0644(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits do not apply on Windows")
	}
	path := configPath(t)
	if err := config.Save(path, config.Config{DateFormat: "iso"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := info.Mode().Perm(), os.FileMode(0o644); got != want {
		t.Errorf("config file mode = %v, want %v", got, want)
	}
}

func TestUpdateChecksAreOnUnlessTurnedOff(t *testing.T) {
	tests := []struct {
		value config.Switch
		want  bool
	}{
		{"", true},
		{"true", true},
		{"false", false},
	}
	for _, tt := range tests {
		t.Run("check_for_updates="+string(tt.value), func(t *testing.T) {
			c := config.Config{CheckForUpdates: tt.value}
			if got := c.UpdateChecks(); got != tt.want {
				t.Errorf("UpdateChecks() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckForUpdatesIsWrittenAndReadAsATOMLBool(t *testing.T) {
	path := configPath(t)
	if err := config.Save(path, config.Config{CheckForUpdates: "false"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "check_for_updates = false\n") {
		t.Errorf("saved file does not write check_for_updates as a bool:\n%s", data)
	}

	hand := writeConfig(t, "check_for_updates = true\n")
	if got := mustLoad(t, hand).CheckForUpdates; got != "true" {
		t.Errorf("Load(check_for_updates = true) = %q, want \"true\"", got)
	}
}
