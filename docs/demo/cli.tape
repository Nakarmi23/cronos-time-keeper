# The README's CLI demo. `make demo` records it again, with the TUI demo,
# using https://github.com/charmbracelet/vhs. It runs bin/cronos against a
# throwaway HOME filled with sample data, never your own. The sample
# Entries are dated the two days before, so record it from Wednesday on
# to keep them all in the week shown.

Output docs/demo/cli.gif

Set Shell bash
Set FontSize 15
Set Width 1100
Set Height 540
Set Padding 16
Set TypingSpeed 45ms
Set Theme "Catppuccin Mocha"

Hide
Type "export PATH=$PWD/bin:$PATH HOME=$(mktemp -d) PS1='$ '" Enter
Type `ago() { date -v-${1}d +%F 2>/dev/null || date -d "$1 days ago" +%F; }` Enter
Type "cronos client add 'Globex' --currency EUR --rate 95 && cronos project add 'Data Pipeline' --client globex" Enter
Type "cronos entry add --project data-pipeline --date $(ago 2) --start 09:00 --duration 3h -d 'Nightly import job'" Enter
Type "cronos entry add --project data-pipeline --date $(ago 1) --start 10:00 --duration 1h45m -d 'Retry failed loads'" Enter
Type "clear" Enter
Show

# Set up a Client and a Project.
Type `cronos client add "Acme Corp" --currency USD --rate 80` Sleep 300ms Enter
Sleep 1.5s
Type `cronos project add "Website Redesign" --client acme-corp` Sleep 300ms Enter
Sleep 2.5s

# Log time you forgot to track.
Hide
Type "clear" Enter
Show
Type `cronos entry add --project website-redesign --date yesterday --start 2pm --duration 1h30m -d "Landing page review"` Sleep 300ms Enter
Sleep 3s

# Run a Timer.
Hide
Type "clear" Enter
Show
Type `cronos start website-redesign -d "Fix login bug"` Sleep 300ms Enter
Sleep 3s
Hide
Type "clear" Enter
Show
Type "cronos status" Sleep 300ms Enter
Sleep 3s
Hide
Type "clear" Enter
Show
Type "cronos stop" Sleep 300ms Enter
Sleep 2.5s

# See the week, as a table or as JSON for scripts.
Hide
Type "clear" Enter
Show
Type "cronos entry list" Sleep 300ms Enter
Sleep 3s
Type "cronos client list" Sleep 300ms Enter
Sleep 3s
Hide
Type "clear" Enter
Show
Type "cronos client list --json" Sleep 300ms Enter
Sleep 4s
