package board

import (
	"slices"
	"strings"

	"github.com/zeckitoz/taiga-tui/internal/domain"
)

// The rejections of a comment.
const (
	ErrNoCommentPermission Rejection = "You don't have permission to comment on tasks"
	ErrNoCommentText       Rejection = "A comment needs text"
)

// CommentTarget is the Task a comment goes on.
type CommentTarget struct {
	ID    int64
	Ref   int
	Title string
}

// CommentTask is the effect of commenting on a Task. Its result goes back
// into Taskboard.TaskCommented.
type CommentTask struct {
	ID      int64
	Ref     int
	Version int
	Sprint  int64
	Text    string
}

func (CommentTask) isEffect() {}

// CommentTarget returns the selected Task to comment on, or false if no Task
// is selected. It returns a Rejection if the Team Member may not comment on
// Tasks or a change of the Task is still being saved.
func (t Taskboard) CommentTarget() (CommentTarget, bool, error) {
	task, ok := t.selectedTask()
	if !ok {
		return CommentTarget{}, false, nil
	}
	if !t.project.Permissions.CommentTask {
		return CommentTarget{}, false, ErrNoCommentPermission
	}
	if t.saves.saving(TaskItem, task.ID) {
		return CommentTarget{}, false, ErrStillSaving
	}
	return CommentTarget{ID: task.ID, Ref: task.Ref, Title: task.Title}, true, nil
}

// CommentTask returns the effect of commenting text on the Task of target
// with its current version, or a Rejection if text is blank.
func (t Taskboard) CommentTask(target CommentTarget, text string) (CommentTask, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return CommentTask{}, ErrNoCommentText
	}
	version := 0
	if i := slices.IndexFunc(t.content.Tasks, func(task domain.Task) bool { return task.ID == target.ID }); i >= 0 {
		version = t.content.Tasks[i].Version
	}
	return CommentTask{ID: target.ID, Ref: target.Ref, Version: version, Sprint: t.sprint.ID, Text: text}, nil
}

// TaskCommented takes the Task as Taiga saved it with the comment, whose
// version the comment bumped. A result for another Sprint is ignored.
func (t Taskboard) TaskCommented(comment CommentTask, saved domain.Task) Taskboard {
	if comment.Sprint != t.sprint.ID {
		return t
	}
	return t.ReplaceTask(saved)
}
