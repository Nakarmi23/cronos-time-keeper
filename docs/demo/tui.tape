# The README's TUI demo. `make demo` records it again, with the CLI demo,
# using https://github.com/charmbracelet/vhs. It runs bin/cronos against a
# throwaway HOME filled with sample data, never your own. The sample
# Entries are dated the two days before, so record it from Wednesday on
# to keep them all in the week shown.

Output docs/demo/tui.gif

Set Shell bash
Set FontSize 15
Set Width 1400
Set Height 760
Set Padding 16
Set TypingSpeed 60ms
Set Theme "Catppuccin Mocha"

Hide
Type "export PATH=$PWD/bin:$PATH HOME=$(mktemp -d) PS1='$ '" Enter
Type "cronos client add 'Acme Corp' --currency USD --rate 80 && cronos client add 'Globex' --currency EUR --rate 95" Enter
Type "cronos project add 'Website Redesign' --client acme-corp && cronos project add 'Mobile App' --client acme-corp --rate 95" Enter
Type "cronos project add 'Data Pipeline' --client globex && cronos project add 'Blog' --currency USD" Enter
Type `ago() { date -v-${1}d +%F 2>/dev/null || date -d "$1 days ago" +%F; }` Enter
Type "cronos entry add --project mobile-app --date $(ago 2) --start 09:00 --duration 3h30m -d 'Push notifications'" Enter
Type "cronos entry add --project data-pipeline --date $(ago 2) --start 13:30 --duration 2h -d 'Nightly import job'" Enter
Type "cronos entry add --project website-redesign --date $(ago 1) --start 08:30 --duration 1h15m -d 'Fix login bug'" Enter
Type "cronos entry add --project blog --date $(ago 1) --start 14:00 --duration 45m -d 'Draft post on time tracking'" Enter
Type "cronos entry add --project website-redesign --date $(ago 1) --start 15:00 --duration 1h30m -d 'Landing page review'" Enter
Type "cronos start website-redesign -d 'Checkout flow' >/dev/null" Enter
Type "clear" Enter
Show

Type "cronos" Sleep 400ms Enter
Sleep 2.5s

# Walk the Clients, then narrow to Acme Corp.
Type "j" Sleep 700ms
Type "j" Sleep 900ms
Enter Sleep 2s

# Over to Projects and Entries.
Tab Sleep 1.2s
Type "j" Sleep 800ms
Tab Sleep 1.5s
Type "j" Sleep 800ms
Type "j" Sleep 1.2s

# Back out to everything, and show the help.
Type "X" Sleep 1.5s
Type "?" Sleep 3s
Escape Sleep 1s

# Search the Entries.
Type "/" Sleep 400ms
Type "landing" Sleep 1.5s
Enter Sleep 2s
Escape Sleep 1s

Type "q" Sleep 500ms
