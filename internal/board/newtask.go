package board

import (
	"slices"
	"strings"

	"github.com/zeckitoz/taiga-tui/internal/domain"
)

// The rejections of a new Task.
const (
	ErrNoAddTaskPermission Rejection = "You don't have permission to add tasks"
	ErrNoTitle             Rejection = "A task needs a title"
)

// NewTaskTarget is the User Story of the Sprint a new Task goes into, the
// zero value for none.
type NewTaskTarget struct {
	UserStory int64
	Ref       int
	Title     string
}

// CreateTask is the effect of creating a Task. Its result goes back into
// Taskboard.TaskCreated.
type CreateTask struct {
	Task domain.NewTask
}

func (CreateTask) isEffect() {}

// NewTaskTarget returns where a new Task goes: into the selected User Story,
// the User Story of the selected Task, or into none if the selection is in
// the group of Tasks without User Story or there is none. It returns a
// Rejection if the Team Member may not add Tasks.
func (t Taskboard) NewTaskTarget() (NewTaskTarget, error) {
	if !t.project.Permissions.AddTask {
		return NewTaskTarget{}, ErrNoAddTaskPermission
	}
	i := t.SelectedIndex()
	if i < 0 {
		return NewTaskTarget{}, nil
	}
	us := t.groups[t.items()[i].group].userStory
	return NewTaskTarget{UserStory: us.ID, Ref: us.Ref, Title: us.Title}, nil
}

// CreateTask returns the effect of creating a Task with the given title in
// target and the Sprint, or a Rejection if the title is blank.
func (t Taskboard) CreateTask(target NewTaskTarget, title string) (CreateTask, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return CreateTask{}, ErrNoTitle
	}
	return CreateTask{Task: domain.NewTask{
		Project:   t.project.ID,
		Sprint:    t.sprint.ID,
		UserStory: target.UserStory,
		Title:     title,
	}}, nil
}

// TaskCreated shows the Task as Taiga created it from the result of create,
// expanding its User Story and selecting it, and returns the effect of
// reloading its User Story, whose closed state may have changed with it. A
// result for another Sprint is ignored.
func (t Taskboard) TaskCreated(create CreateTask, created domain.Task) (Taskboard, Effect) {
	if create.Task.Sprint != t.sprint.ID {
		return t, nil
	}
	t.content.Tasks = append(slices.Clone(t.content.Tasks), created) // never share the list with the receiver
	t = t.setCollapsed(created.UserStory, false).regrouped()
	if slices.ContainsFunc(t.items(), func(r itemRow) bool { return r.item == item{task: true, id: created.ID} }) {
		t.cursor = item{task: true, id: created.ID}
	}
	if created.UserStory == 0 || !slices.ContainsFunc(t.content.UserStories, func(s domain.UserStory) bool { return s.ID == created.UserStory }) {
		return t, nil
	}
	return t, ReloadUserStory{ID: created.UserStory, Sprint: t.sprint.ID}
}
