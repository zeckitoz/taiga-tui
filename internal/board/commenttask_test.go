package board_test

import (
	"errors"
	"testing"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/domain"
)

func TestCommentTargetIsTheSelectedTask(t *testing.T) {
	tb := press(newTaskboard(), down) // T#33 "Form"

	got, ok, err := tb.CommentTarget()

	if err != nil || !ok || got != (board.CommentTarget{ID: 903, Ref: 33, Title: "Form"}) {
		t.Errorf("got %+v, %v, %v", got, ok, err)
	}
	if _, ok, err := newTaskboard().CommentTarget(); ok || err != nil {
		t.Errorf("User Story row: ok %v, err %v", ok, err)
	}
}

func TestCommentTargetNeedsThePermission(t *testing.T) {
	p := scrum
	p.Permissions.CommentTask = false
	tb := press(board.NewTaskboard(p, sprint, sprintContent, me), down)

	if _, _, err := tb.CommentTarget(); !errors.Is(err, board.ErrNoCommentPermission) {
		t.Errorf("got %v, want ErrNoCommentPermission", err)
	}
}

func TestCommentTaskSendsTheTrimmedTextWithTheCurrentVersion(t *testing.T) {
	c := sprintContent
	c.Tasks = append([]domain.Task(nil), sprintContent.Tasks...)
	c.Tasks[2].Version = 7 // T#33
	tb := press(board.NewTaskboard(scrum, sprint, c, me), down)
	target, _, _ := tb.CommentTarget()

	got, err := tb.CommentTask(target, "  Looks good \n")

	if err != nil || got != (board.CommentTask{ID: 903, Ref: 33, Version: 7, Sprint: 5, Text: "Looks good"}) {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := tb.CommentTask(target, " "); !errors.Is(err, board.ErrNoCommentText) {
		t.Errorf("blank: %v, want ErrNoCommentText", err)
	}
}

func TestTaskCommentedTakesTheBumpedVersion(t *testing.T) {
	tb := press(newTaskboard(), down)
	target, _, _ := tb.CommentTarget()
	comment, _ := tb.CommentTask(target, "Looks good")
	saved := sprintContent.Tasks[2]
	saved.Version = 1

	tb = tb.TaskCommented(comment, saved)

	next, _ := tb.CommentTask(target, "Again")
	if next.Version != 1 {
		t.Errorf("next comment sends version %d, want 1", next.Version)
	}
}
