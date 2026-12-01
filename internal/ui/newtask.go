package ui

import (
	"context"
	"errors"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/config"
	"github.com/zeckitoz/taiga-tui/internal/domain"
	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

// taskCreatedMsg is the result of creating a Task: the Task as Taiga created
// it, or the error.
type taskCreatedMsg struct {
	create board.CreateTask
	task   domain.Task
	err    error
}

// newTaskHeading names the User Story a new Task goes into.
func newTaskHeading(target board.NewTaskTarget) string {
	if target.UserStory == 0 {
		return "New task without user story"
	}
	return "New task in #" + strconv.Itoa(target.Ref) + " " + plainText(target.Title)
}

// openNewTask asks for the title of a new Task in the User Story of the
// selected row of the Taskboard, or tells why the Team Member cannot add one.
func (a App) openNewTask() (App, tea.Cmd) {
	tb, ok := a.sprints.Taskboard()
	if !ok {
		return a, nil
	}
	target, err := tb.NewTaskTarget()
	if err != nil {
		a.status = append(a.status, statusMsg{text: err.Error(), hint: true})
		a.scrollBoard()
		return a, nil
	}
	a.prompt = newTextPrompt(newTaskHeading(target), "Title", newTaskPurpose{target}, a.width)
	a.helpOpen = false // the prompt has its own footer
	return a, nil
}

// createTask creates the Task with the given title in target, or tells why
// it cannot and keeps the prompt open.
func (a App) createTask(target board.NewTaskTarget, title string) (App, tea.Cmd) {
	tb, ok := a.sprints.Taskboard()
	if !ok {
		a.prompt = nil
		return a, nil
	}
	create, err := tb.CreateTask(target, title)
	if err != nil {
		return a.promptRejected(err), nil
	}
	a.prompt = nil
	return a.runEffect(create, config.BoardTaskboard)
}

// createTaskCmd returns the command that creates the Task of create. Like a
// save it is never canceled, because the Task is created on the server anyway.
func createTaskCmd(api Taiga, create board.CreateTask) tea.Cmd {
	return func() tea.Msg {
		task, err := api.CreateTask(context.Background(), create.Task)
		return taskCreatedMsg{create: create, task: task, err: err}
	}
}

// taskCreated shows the created Task on the Taskboard, or why it could not
// be created.
func (a App) taskCreated(msg taskCreatedMsg) (tea.Model, tea.Cmd) {
	if errors.Is(msg.err, taiga.ErrSessionExpired) {
		return a.sessionExpired(), nil
	}
	if msg.err != nil {
		a.status = append(a.status, statusMsg{text: "Couldn't create task: " + reason(msg.err), isErr: true, hint: true})
		a.scrollBoard()
		return a, nil
	}
	tb, ok := a.sprints.Taskboard()
	if !ok {
		return a, nil
	}
	tb, eff := tb.TaskCreated(msg.create, msg.task)
	a.sprints = a.sprints.WithTaskboard(tb)
	a.scrollBoard()
	a, cmd := a.runEffect(eff, config.BoardTaskboard)
	a, detail := a.loadDetail()
	return a, tea.Batch(cmd, detail)
}
