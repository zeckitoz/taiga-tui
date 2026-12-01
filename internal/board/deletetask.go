package board

import (
	"slices"

	"github.com/zeckitoz/taiga-tui/internal/domain"
)

// ErrNoDeleteTaskPermission is the rejection of a delete without permission.
const ErrNoDeleteTaskPermission Rejection = "You don't have permission to delete tasks"

// ConfirmDeleteTask names the Task the Team Member has to confirm the delete
// of. Passing it to ConfirmDeleteTask confirms it.
type ConfirmDeleteTask struct {
	ID    int64
	Ref   int
	Title string
}

// DeleteTask is the effect of deleting a Task. Its result goes back into
// Taskboard.TaskDeleted.
type DeleteTask struct {
	ID        int64
	Ref       int
	Sprint    int64
	UserStory int64
}

func (DeleteTask) isEffect() {}

// AskDeleteTask returns the question to confirm the delete of the selected
// Task, or false if no Task is selected. It returns a Rejection if the Team
// Member may not delete Tasks or a change of the Task is still being saved.
func (t Taskboard) AskDeleteTask() (ConfirmDeleteTask, bool, error) {
	task, ok := t.selectedTask()
	if !ok {
		return ConfirmDeleteTask{}, false, nil
	}
	if !t.project.Permissions.DeleteTask {
		return ConfirmDeleteTask{}, false, ErrNoDeleteTaskPermission
	}
	if t.saves.saving(TaskItem, task.ID) {
		return ConfirmDeleteTask{}, false, ErrStillSaving
	}
	return ConfirmDeleteTask{ID: task.ID, Ref: task.Ref, Title: task.Title}, true, nil
}

// ConfirmDeleteTask returns the effect of deleting the Task of asked, or
// false if the Taskboard no longer shows it, e.g. after a reload.
func (t Taskboard) ConfirmDeleteTask(asked ConfirmDeleteTask) (DeleteTask, bool) {
	i := slices.IndexFunc(t.content.Tasks, func(task domain.Task) bool { return task.ID == asked.ID })
	if i < 0 {
		return DeleteTask{}, false
	}
	task := t.content.Tasks[i]
	return DeleteTask{ID: task.ID, Ref: task.Ref, Sprint: t.sprint.ID, UserStory: task.UserStory}, true
}

// TaskDeleted removes the Task of del, selecting the next row, and returns
// the effect of reloading its User Story, whose closed state may have changed
// with it. A result for another Sprint is ignored.
func (t Taskboard) TaskDeleted(del DeleteTask) (Taskboard, Effect) {
	if del.Sprint != t.sprint.ID {
		return t, nil
	}
	t.content.Tasks = slices.DeleteFunc(slices.Clone(t.content.Tasks), func(task domain.Task) bool { return task.ID == del.ID }) // never share the list with the receiver
	t = t.regrouped()
	if del.UserStory == 0 || !slices.ContainsFunc(t.content.UserStories, func(s domain.UserStory) bool { return s.ID == del.UserStory }) {
		return t, nil
	}
	return t, ReloadUserStory{ID: del.UserStory, Sprint: t.sprint.ID}
}

// selectedTask returns the selected Task, or false if no Task row is
// selected.
func (t Taskboard) selectedTask() (domain.Task, bool) {
	i := t.SelectedIndex()
	if i < 0 || !t.cursor.task {
		return domain.Task{}, false
	}
	r := t.items()[i]
	return t.groups[r.group].tasks[r.task], true
}
