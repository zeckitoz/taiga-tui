package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/config"
	"github.com/zeckitoz/taiga-tui/internal/domain"
	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

// newTaskKeys is the footer while the title of a new Task is typed.
const newTaskKeys = "↵ create · esc cancel"

// newTaskPrompt asks for the title of a new Task in target. It is an overlay
// over the Taskboard.
type newTaskPrompt struct {
	target board.NewTaskTarget
	title  textinput.Model
}

// taskCreatedMsg is the result of creating a Task: the Task as Taiga created
// it, or the error.
type taskCreatedMsg struct {
	create board.CreateTask
	task   domain.Task
	err    error
}

func newNewTaskPrompt(target board.NewTaskTarget, w int) *newTaskPrompt {
	p := &newTaskPrompt{target: target, title: newField()}
	p.title.Prompt = "❯ "
	p.title.Placeholder = "Title"
	p.title.Focus()
	p.setWidth(w)
	return p
}

// setWidth fits the title into the box of a board area w cells wide.
func (p *newTaskPrompt) setWidth(w int) {
	boxW, _ := paletteBox(w, 0)
	// The prompt and the cursor take three cells.
	p.title.SetWidth(max(1, boxW-paletteFrame-3))
}

// heading names the User Story the Task goes into.
func (p newTaskPrompt) heading() string {
	if p.target.UserStory == 0 {
		return "New task without user story"
	}
	return "New task in #" + strconv.Itoa(p.target.Ref) + " " + plainText(p.target.Title)
}

// view renders the box for a board area w cells wide.
func (p newTaskPrompt) view(w int) string {
	boxW, _ := paletteBox(w, 0)
	inner := boxW - paletteFrame
	if inner <= 0 {
		return ""
	}
	lines := []string{fit(titleStyle.Render(p.heading()), inner), fit(p.title.View(), inner)}
	return paletteStyle.Width(boxW).Render(strings.Join(lines, "\n"))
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
	a.newTask = newNewTaskPrompt(target, a.width)
	a.helpOpen = false // the prompt has its own footer
	return a, nil
}

// updateNewTask handles msg while the title of a new Task is typed: enter
// creates the Task, esc cancels, anything else edits the title.
func (a App) updateNewTask(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			a.newTask = nil
			return a, nil
		case "enter":
			return a.createTask()
		}
	}
	prompt := *a.newTask
	var cmd tea.Cmd
	prompt.title, cmd = prompt.title.Update(msg)
	a.newTask = &prompt
	return a, cmd
}

// createTask creates the Task with the typed title, or tells why it cannot
// and keeps the prompt open.
func (a App) createTask() (App, tea.Cmd) {
	tb, ok := a.sprints.Taskboard()
	if !ok {
		a.newTask = nil
		return a, nil
	}
	create, err := tb.CreateTask(a.newTask.target, a.newTask.title.Value())
	if err != nil {
		a.status = append(a.status, statusMsg{text: err.Error(), hint: true})
		a.scrollBoard()
		return a, nil
	}
	a.newTask = nil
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
