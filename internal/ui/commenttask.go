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

// taskCommentedMsg is the result of commenting on a Task: the Task as Taiga
// saved it, or the error.
type taskCommentedMsg struct {
	comment board.CommentTask
	task    domain.Task
	err     error
}

// openComment asks for a comment on the selected Task of the Taskboard, or
// tells why the Team Member cannot comment. It does nothing if no Task is
// selected.
func (a App) openComment() (App, tea.Cmd) {
	tb, ok := a.sprints.Taskboard()
	if !ok {
		return a, nil
	}
	target, ok, err := tb.CommentTarget()
	switch {
	case err != nil:
		a.status = append(a.status, statusMsg{text: err.Error(), hint: true})
		a.scrollBoard()
	case ok:
		heading := "Comment on #" + strconv.Itoa(target.Ref) + " " + plainText(target.Title)
		a.prompt = newTextPrompt(heading, "Comment", commentPurpose{target}, a.width)
		a.helpOpen = false // the prompt has its own footer
	}
	return a, nil
}

// commentTask sends text as a comment on the Task of target, or tells why it
// cannot and keeps the prompt open.
func (a App) commentTask(target board.CommentTarget, text string) (App, tea.Cmd) {
	tb, ok := a.sprints.Taskboard()
	if !ok {
		a.prompt = nil
		return a, nil
	}
	comment, err := tb.CommentTask(target, text)
	if err != nil {
		return a.promptRejected(err), nil
	}
	a.prompt = nil
	return a.runEffect(comment, config.BoardTaskboard)
}

// commentTaskCmd returns the command that sends the comment. Like a save it
// is never canceled, because the comment is saved on the server anyway.
func commentTaskCmd(api Taiga, comment board.CommentTask) tea.Cmd {
	return func() tea.Msg {
		task, err := api.CommentTask(context.Background(), comment.ID, comment.Version, comment.Text)
		return taskCommentedMsg{comment: comment, task: task, err: err}
	}
}

// taskCommented gives the Taskboard the Task with its bumped version and
// confirms the comment, or tells why it could not be sent.
func (a App) taskCommented(msg taskCommentedMsg) (tea.Model, tea.Cmd) {
	item := "#" + strconv.Itoa(msg.comment.Ref)
	switch {
	case errors.Is(msg.err, taiga.ErrSessionExpired):
		return a.sessionExpired(), nil
	case msg.err != nil:
		a.status = append(a.status, statusMsg{text: "Couldn't comment on " + item + ": " + reason(msg.err), isErr: true, hint: true})
	default:
		a = a.withTaskboard(func(tb board.Taskboard) board.Taskboard { return tb.TaskCommented(msg.comment, msg.task) })
		a.status = append(a.status, statusMsg{text: "Commented on " + item, transient: true})
	}
	a.scrollBoard()
	return a, nil
}
