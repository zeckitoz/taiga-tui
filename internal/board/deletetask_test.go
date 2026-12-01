package board_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/domain"
)

func TestAskDeleteTaskNamesTheSelectedTask(t *testing.T) {
	tb := press(newTaskboard(), down) // T#33 "Form" of #15

	got, ok, err := tb.AskDeleteTask()

	if err != nil || !ok {
		t.Fatalf("ok %v, err %v", ok, err)
	}
	if got != (board.ConfirmDeleteTask{ID: 903, Ref: 33, Title: "Form"}) {
		t.Errorf("got %+v", got)
	}
}

func TestAskDeleteTaskOnAUserStoryRowDoesNothing(t *testing.T) {
	_, ok, err := newTaskboard().AskDeleteTask()

	if ok || err != nil {
		t.Errorf("ok %v, err %v", ok, err)
	}
}

func TestAskDeleteTaskNeedsThePermission(t *testing.T) {
	p := scrum
	p.Permissions.DeleteTask = false
	tb := press(board.NewTaskboard(p, sprint, sprintContent, me), down)

	_, _, err := tb.AskDeleteTask()

	if !errors.Is(err, board.ErrNoDeleteTaskPermission) {
		t.Errorf("got %v, want ErrNoDeleteTaskPermission", err)
	}
}

func TestConfirmDeleteTaskReturnsTheEffectWhileTheTaskIsShown(t *testing.T) {
	tb := press(newTaskboard(), down)
	asked, _, _ := tb.AskDeleteTask()

	got, ok := tb.ConfirmDeleteTask(asked)

	if !ok || got != (board.DeleteTask{ID: 903, Ref: 33, Sprint: 5, UserStory: 502}) {
		t.Errorf("got %+v, %v", got, ok)
	}
	gone := tb.Reload(domain.SprintContent{UserStories: sprintContent.UserStories})
	if _, ok := gone.ConfirmDeleteTask(asked); ok {
		t.Error("confirmed the delete of a Task that is no longer shown")
	}
}

func TestTaskDeletedRemovesTheTaskSelectsTheNextRowAndReloadsItsUserStory(t *testing.T) {
	tb := press(newTaskboard(), down, down, down) // T#32 of #12
	asked, _, _ := tb.AskDeleteTask()
	del, _ := tb.ConfirmDeleteTask(asked)

	tb, eff := tb.TaskDeleted(del)

	want := []string{"US#15", "T#33", "US#12", "T#31*", "US#20", "none", "US-", "T#41", "T#40"}
	if got := refs(tb); !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if eff != (board.ReloadUserStory{ID: 501, Sprint: 5}) {
		t.Errorf("effect %#v", eff)
	}
}

func TestTaskDeletedForAnotherSprintIsIgnored(t *testing.T) {
	tb := newTaskboard()

	got, eff := tb.TaskDeleted(board.DeleteTask{ID: 903, Sprint: 6})

	if !slices.Equal(refs(got), refs(tb)) || eff != nil {
		t.Errorf("got %v with %#v", refs(got), eff)
	}
}
