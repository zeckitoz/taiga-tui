package ui

import (
	"context"
	"errors"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/config"
	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

// taskDeletedMsg is the result of deleting a Task.
type taskDeletedMsg struct {
	del board.DeleteTask
	err error
}

// askDeleteTask asks to confirm the delete of the selected Task of the
// Taskboard, or tells why it cannot be deleted. It does nothing if no Task is
// selected.
func (a App) askDeleteTask() (App, tea.Cmd) {
	tb, ok := a.sprints.Taskboard()
	if !ok {
		return a, nil
	}
	asked, ok, err := tb.AskDeleteTask()
	switch {
	case err != nil:
		a.status = append(a.status, statusMsg{text: err.Error(), hint: true})
	case ok:
		a.askedDelete = &asked
		a.status = append(a.status, statusMsg{text: "Delete #" + strconv.Itoa(asked.Ref) + " " + plainText(asked.Title) + "? y/n", hint: true})
	}
	a.scrollBoard()
	return a, nil
}

// answerDeleteTask handles the key that answers the question of a delete: y
// deletes the Task, any other key keeps it.
func (a App) answerDeleteTask(key tea.KeyPressMsg) (App, tea.Cmd) {
	asked := *a.askedDelete
	a.askedDelete = nil
	tb, ok := a.sprints.Taskboard()
	if key.String() != "y" || !ok {
		return a, nil
	}
	del, ok := tb.ConfirmDeleteTask(asked)
	if !ok {
		return a, nil
	}
	return a.runEffect(del, config.BoardTaskboard)
}

// deleteTaskCmd returns the command that deletes the Task of del. Like a save
// it is never canceled, because the delete takes effect on the server anyway.
func deleteTaskCmd(api Taiga, del board.DeleteTask) tea.Cmd {
	return func() tea.Msg {
		return taskDeletedMsg{del: del, err: api.DeleteTask(context.Background(), del.ID)}
	}
}

// taskDeleted removes the deleted Task from the Taskboard, or tells why it
// could not be deleted. A Task that is already gone counts as deleted.
func (a App) taskDeleted(msg taskDeletedMsg) (tea.Model, tea.Cmd) {
	switch {
	case errors.Is(msg.err, taiga.ErrSessionExpired):
		return a.sessionExpired(), nil
	case msg.err != nil && !errors.Is(msg.err, taiga.ErrNotFound):
		a.status = append(a.status, statusMsg{text: "Couldn't delete #" + strconv.Itoa(msg.del.Ref) + ": " + reason(msg.err), isErr: true, hint: true})
		a.scrollBoard()
		return a, nil
	}
	tb, ok := a.sprints.Taskboard()
	if !ok {
		return a, nil
	}
	tb, eff := tb.TaskDeleted(msg.del)
	a.sprints = a.sprints.WithTaskboard(tb)
	a.scrollBoard()
	a, cmd := a.runEffect(eff, config.BoardTaskboard)
	a, detail := a.loadDetail()
	return a, tea.Batch(cmd, detail)
}
