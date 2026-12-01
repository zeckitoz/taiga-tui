package board_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/domain"
)

func TestEditTargetIsTheSelectedTaskWithItsAssignee(t *testing.T) {
	tb := press(newTaskboard(), down, down, down, down) // T#31, Alice

	got, ok, err := tb.EditTarget()

	if err != nil || !ok || got != (board.EditTarget{ID: 901, Ref: 31, Title: "Card number", Assignee: 42}) {
		t.Errorf("got %+v, %v, %v", got, ok, err)
	}
}

func TestEditTargetNeedsThePermissionToChangeTasks(t *testing.T) {
	p := scrum
	p.Permissions.ModifyTask = false
	tb := press(board.NewTaskboard(p, sprint, sprintContent, me), down)

	if _, _, err := tb.EditTarget(); err == nil || err.Error() != "You don't have permission to change tasks" {
		t.Errorf("got %v", err)
	}
}

func TestEditTaskSendsOnlyWhatChangedWithTheCurrentVersion(t *testing.T) {
	tb := press(newTaskboard(), down, down, down, down)
	target, _, _ := tb.EditTarget()
	text := "Luhn check"
	tests := []struct {
		name  string
		patch domain.TaskPatch
		want  domain.TaskPatch
	}{
		{name: "title", patch: domain.TaskPatch{Title: "  Card check "}, want: domain.TaskPatch{Title: "Card check"}},
		{name: "same title", patch: domain.TaskPatch{Title: "Card number", Assignee: 43}, want: domain.TaskPatch{Assignee: 43}},
		{name: "description", patch: domain.TaskPatch{Description: &text}, want: domain.TaskPatch{Description: &text}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tb.EditTask(target, tt.patch)

			if err != nil {
				t.Fatal(err)
			}
			if got.ID != 901 || got.Ref != 31 || got.Sprint != 5 || got.Patch.Title != tt.want.Title || got.Patch.Assignee != tt.want.Assignee || (got.Patch.Description == nil) != (tt.want.Description == nil) {
				t.Errorf("got %+v, want patch %+v", got, tt.want)
			}
		})
	}
}

func TestEditTaskRejectsABlankTitleAndNoChange(t *testing.T) {
	tb := press(newTaskboard(), down, down, down, down)
	target, _, _ := tb.EditTarget()

	if _, err := tb.EditTask(target, domain.TaskPatch{Title: " "}); !errors.Is(err, board.ErrNoTitle) {
		t.Errorf("blank title: %v", err)
	}
	if _, err := tb.EditTask(target, domain.TaskPatch{Title: "Card number", Assignee: 42}); !errors.Is(err, board.ErrNothingChanged) {
		t.Errorf("same title and Assignee: %v", err)
	}
}

func TestTaskEditedShowsTheSavedTask(t *testing.T) {
	tb := press(newTaskboard(), down, down, down, down)
	target, _, _ := tb.EditTarget()
	edit, _ := tb.EditTask(target, domain.TaskPatch{Title: "Card check"})
	saved := sprintContent.Tasks[0]
	saved.Title, saved.Version = "Card check", 1

	tb = tb.TaskEdited(edit, saved)

	if i := slices.IndexFunc(tb.Rows(), func(r board.TaskboardRow) bool { return r.Selected }); i < 0 || tb.Rows()[i].Title != "Card check" {
		t.Errorf("rows %+v", tb.Rows())
	}
}

func TestTaskNotEditedReloadsTheBoardOnAConflict(t *testing.T) {
	tb := press(newTaskboard(), down)
	target, _, _ := tb.EditTarget()
	edit, _ := tb.EditTask(target, domain.TaskPatch{Title: "X"})

	_, eff := tb.TaskNotEdited(edit, board.SaveConflict)

	if eff != (board.ReloadBoard{}) {
		t.Errorf("effect %#v, want ReloadBoard", eff)
	}
}
