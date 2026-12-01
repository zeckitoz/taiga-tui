package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// keyHelp explains one key in the full help.
type keyHelp struct{ key, desc string }

// commonHelp are the keys of both boards, after their own.
var commonHelp = []keyHelp{
	{"r", "refresh"},
	{": ctrl+k", "menu: boards, sprints, projects"},
	{"? esc", "close help"},
	{"q ctrl+c", "quit"},
}

// kanbanHelp are the keys of the Kanban Board.
var kanbanHelp = []keyHelp{
	{"←/→ h/l", "previous / next tab"},
	{"↑/↓ j/k", "move"},
	{"↵ enter", "show / hide detail"},
	{"a", "assign to me"},
	{"s", "pick a status"},
	{"m", "show only my user stories / all"},
}

// taskboardHelp are the keys of the Taskboard.
var taskboardHelp = []keyHelp{
	{"↑/↓ j/k", "move"},
	{"↵ enter", "fold / unfold user story, or show / hide detail of a task"},
	{"a", "assign to me"},
	{"s", "pick a status"},
	{"n", "new task in the selected user story"},
	{"d", "delete the selected task"},
	{"c", "comment on the selected task"},
	{"e", "rename the selected task"},
	{"D", "edit the description in $EDITOR"},
	{"A", "assign the selected task to anyone"},
	{"m", "show only my tasks / all"},
}

// helpColumnGap separates the columns of the full help.
const helpColumnGap = 4

// fullHelp renders keys in as many columns as fit into w cells, filled top
// to bottom, as the lines of the expanded footer.
func fullHelp(keys []keyHelp, w int) []string {
	keyW, descW := 0, 0
	for _, k := range keys {
		keyW = max(keyW, ansi.StringWidth(k.key))
		descW = max(descW, ansi.StringWidth(k.desc))
	}
	colW := keyW + 2 + descW
	cols := max(1, min(len(keys), (w-1+helpColumnGap)/(colW+helpColumnGap)))
	rows := (len(keys) + cols - 1) / cols
	lines := make([]string, rows)
	for i, k := range keys {
		r, c := i%rows, i/rows
		if c > 0 {
			lines[r] += strings.Repeat(" ", helpColumnGap)
		}
		cell := labelStyle.Render(fit(k.key, keyW)) + "  " + faintStyle.Render(k.desc)
		if c < cols-1 {
			cell = fit(cell, colW)
		}
		lines[r] += cell
	}
	for i := range lines {
		lines[i] = fit(" "+lines[i], w)
	}
	return lines
}
