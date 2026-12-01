package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

// stubEditor makes the editor return text without starting a process and
// records the text it was opened with.
func stubEditor(h *harness, text string) *string {
	opened := new(string)
	h.app.deps.EditText = func(initial string, done func(string, error) tea.Msg) tea.Cmd {
		*opened = initial
		return func() tea.Msg { return done(text, nil) }
	}
	return opened
}

func TestERenamesTheSelectedTask(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j") // #31

	h.key("e")
	if !strings.Contains(words(h.plainView()), "Rename #31") || h.app.prompt.input.Value() != "Validate card number" {
		t.Fatalf("no prompt with the title:\n%s", h.plainView())
	}
	h.key("ctrl+u")
	h.typeText("Luhn check")
	h.key("enter")

	if got := storedTask(t, h, 801); got.Title != "Luhn check" {
		t.Errorf("stored %+v", got)
	}
	if !strings.Contains(h.plainView(), "Luhn check") || h.app.prompt != nil {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestEnterWithTheSameTitleJustClosesThePrompt(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j")
	h.key("e")

	h.key("enter")

	if h.app.prompt != nil || h.taiga.Calls("PatchTask") != 0 {
		t.Errorf("prompt open %v, %d patches", h.app.prompt != nil, h.taiga.Calls("PatchTask"))
	}
}

func TestShiftAAssignsAnyTeamMember(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j") // #31, Alice

	h.key("A")
	h.typeText("bea")
	h.key("enter")

	if got := storedTask(t, h, 801); got.Assignee != bea.ID {
		t.Errorf("stored %+v", got)
	}
	for _, r := range shownTaskboard(h).Rows() {
		if r.Ref == 31 && (len(r.Assignees) != 1 || r.Assignees[0].Name != bea.FullName) {
			t.Errorf("row shows %+v", r.Assignees)
		}
	}
}

func TestShiftDEditsTheDescriptionInTheEditor(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	opened := stubEditor(h, "Check the Luhn sum.\n")
	h.key("j")

	h.key("D")

	if !strings.HasPrefix(*opened, "Run the Luhn check") {
		t.Errorf("editor opened with %q", *opened)
	}
	if got := storedTask(t, h, 801); got.Description != "Check the Luhn sum." {
		t.Errorf("stored %q", got.Description)
	}
}

func TestAnUnchangedDescriptionIsNotSaved(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	stubEditor(h, webShopTasks[0].Description+"\n")
	h.key("j")

	h.key("D")

	if h.taiga.Calls("PatchTask") != 0 || !strings.Contains(h.plainView(), "Description unchanged") {
		t.Errorf("%d patches:\n%s", h.taiga.Calls("PatchTask"), h.plainView())
	}
}

func TestConflictingEditReloadsAndTellsWhy(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.taiga.FailNext("PatchTask", taiga.ErrConflict)
	h.key("j")
	h.key("e")
	h.typeText("!")

	h.key("enter")

	if !strings.Contains(h.plainView(), "#31 was changed by someone else") {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestEditorCommandFallsBackToVi(t *testing.T) {
	tests := []struct {
		visual, editor string
		want           []string
	}{
		{visual: "nvim", editor: "nano", want: []string{"nvim"}},
		{editor: "code --wait", want: []string{"code", "--wait"}},
		{visual: "   ", editor: "  ", want: []string{"vi"}},
		{want: []string{"vi"}},
	}
	for _, tt := range tests {
		if got := editorCommand(tt.visual, tt.editor); !slices.Equal(got, tt.want) {
			t.Errorf("VISUAL %q, EDITOR %q: got %q, want %q", tt.visual, tt.editor, got, tt.want)
		}
	}
}
