package board

import (
	"slices"
	"strings"

	"github.com/zeckitoz/taiga-tui/internal/domain"
)

// ErrNothingChanged is the rejection of an edit that changes nothing.
const ErrNothingChanged Rejection = "Nothing changed"

// EditTarget is the Task an edit changes, as the Taskboard shows it.
type EditTarget struct {
	ID       int64
	Ref      int
	Title    string
	Assignee int64
}

// EditTask is the effect of changing the title, description or Assignee of a
// Task. Its result goes back into Taskboard.TaskEdited or TaskNotEdited.
type EditTask struct {
	ID      int64
	Ref     int
	Version int
	Sprint  int64
	Patch   domain.TaskPatch
}

func (EditTask) isEffect() {}

// EditTarget returns the selected Task to edit, or false if no Task is
// selected. It returns a Rejection if the Team Member may not change Tasks or
// a change of the Task is still being saved.
func (t Taskboard) EditTarget() (EditTarget, bool, error) {
	task, ok := t.selectedTask()
	if !ok {
		return EditTarget{}, false, nil
	}
	if !t.project.Permissions.ModifyTask {
		return EditTarget{}, false, noPermission(TaskItem)
	}
	if t.saves.saving(TaskItem, task.ID) {
		return EditTarget{}, false, ErrStillSaving
	}
	return EditTarget{ID: task.ID, Ref: task.Ref, Title: task.Title, Assignee: task.Assignee}, true, nil
}

// EditTask returns the effect of changing the Task of target by p with its
// current version, leaving out what p would not change. It returns a
// Rejection if the title is blank or nothing would change.
func (t Taskboard) EditTask(target EditTarget, p domain.TaskPatch) (EditTask, error) {
	if p.Title != "" {
		p.Title = strings.TrimSpace(p.Title)
		if p.Title == "" {
			return EditTask{}, ErrNoTitle
		}
	}
	if p.Title == target.Title {
		p.Title = ""
	}
	if p.Assignee == target.Assignee {
		p.Assignee = 0
	}
	if p.Title == "" && p.Assignee == 0 && p.Description == nil {
		return EditTask{}, ErrNothingChanged
	}
	version := 0
	if i := slices.IndexFunc(t.content.Tasks, func(task domain.Task) bool { return task.ID == target.ID }); i >= 0 {
		version = t.content.Tasks[i].Version
	}
	return EditTask{ID: target.ID, Ref: target.Ref, Version: version, Sprint: t.sprint.ID, Patch: p}, nil
}

// TaskEdited takes the Task as Taiga saved it. Descriptions count as
// outdated, so that the detail view loads the new one. A result for another
// Sprint is ignored.
func (t Taskboard) TaskEdited(edit EditTask, saved domain.Task) Taskboard {
	if edit.Sprint != t.sprint.ID {
		return t
	}
	t.descriptions = t.descriptions.reloaded()
	return t.ReplaceTask(saved)
}

// TaskNotEdited returns the effect of reloading the board if the failure f
// of edit asks for it. A result for another Sprint is ignored.
func (t Taskboard) TaskNotEdited(edit EditTask, f SaveFailure) (Taskboard, Effect) {
	if edit.Sprint != t.sprint.ID {
		return t, nil
	}
	return t, reloadOn(f)
}
