package ui

import (
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/config"
	"github.com/zeckitoz/taiga-tui/internal/domain"
	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

// EditTextFunc opens an editor on initial and returns the command that hands
// the edited text, or why editing failed, to done.
type EditTextFunc func(initial string, done func(text string, err error) tea.Msg) tea.Cmd

type (
	// taskEditedMsg is the result of an edit: the Task as Taiga saved it, or
	// the error.
	taskEditedMsg struct {
		edit board.EditTask
		task domain.Task
		err  error
	}
	// descriptionForEditMsg is the Task loaded with its description, which
	// the editor opens with.
	descriptionForEditMsg struct {
		target board.EditTarget
		task   domain.Task
		err    error
	}
	// descriptionEditedMsg is the text the editor returned for the
	// description, which was before.
	descriptionEditedMsg struct {
		target board.EditTarget
		before string
		text   string
		err    error
	}
)

// editTarget returns the selected Task to edit, or tells why it cannot be
// edited. It returns false if there is nothing to edit.
func (a App) editTarget() (App, board.EditTarget, bool) {
	tb, ok := a.sprints.Taskboard()
	if !ok {
		return a, board.EditTarget{}, false
	}
	target, ok, err := tb.EditTarget()
	if err != nil {
		a.status = append(a.status, statusMsg{text: err.Error(), hint: true})
		a.scrollBoard()
	}
	return a, target, ok
}

// openRename asks for the new title of the selected Task, starting with the
// current one.
func (a App) openRename() (App, tea.Cmd) {
	a, target, ok := a.editTarget()
	if !ok {
		return a, nil
	}
	heading := "Rename #" + strconv.Itoa(target.Ref)
	a.prompt = newTextPrompt(heading, "Title", renamePurpose{target}, a.width)
	a.prompt.input.SetValue(target.Title)
	a.prompt.input.CursorEnd()
	a.helpOpen = false // the prompt has its own footer
	return a, nil
}

// openAssigneePalette opens the palette with the Team Members of the project
// to assign the selected Task to.
func (a App) openAssigneePalette() (App, tea.Cmd) {
	a, target, ok := a.editTarget()
	if !ok {
		return a, nil
	}
	entries := make([]paletteEntry, len(a.project.Members))
	for i, m := range a.project.Members {
		name := plainText(cmp.Or(m.FullName, m.Username))
		entries[i] = paletteEntry{kind: entryAssignee, id: m.ID, label: "Assign: " + name, search: name + " " + m.Username, current: m.ID == target.Assignee}
	}
	a.paletteOpen, a.paletteStatus, a.assignFor = true, true, &target
	a.helpOpen = false // the palette has its own footer
	a.palette = newPalette(entries, "Pick an assignee")
	a.palette.setWidth(a.width)
	a.palette.scroll(a.paletteListHeight())
	return a, nil
}

// openDescriptionEditor loads the description of the selected Task and then
// opens it in the editor.
func (a App) openDescriptionEditor() (App, tea.Cmd) {
	a, target, ok := a.editTarget()
	if !ok {
		return a, nil
	}
	api := a.deps.Taiga
	return a, func() tea.Msg {
		task, err := api.Task(context.Background(), target.ID)
		return descriptionForEditMsg{target: target, task: task, err: err}
	}
}

// descriptionForEdit opens the editor on the loaded description.
func (a App) descriptionForEdit(msg descriptionForEditMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return a.editFailed(msg.target.Ref, msg.err), nil
	}
	before := msg.task.Description
	return a, a.deps.EditText(before, func(text string, err error) tea.Msg {
		return descriptionEditedMsg{target: msg.target, before: before, text: text, err: err}
	})
}

// descriptionEdited saves the description the editor returned, unless it is
// unchanged.
func (a App) descriptionEdited(msg descriptionEditedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		a.status = append(a.status, statusMsg{text: "Couldn't edit the description: " + msg.err.Error(), isErr: true, hint: true})
		a.scrollBoard()
		return a, nil
	}
	text := strings.TrimRight(msg.text, "\r\n")
	if text == strings.TrimRight(msg.before, "\r\n") {
		a.status = append(a.status, statusMsg{text: "Description unchanged", transient: true})
		a.scrollBoard()
		return a, nil
	}
	return a.editTask(msg.target, domain.TaskPatch{Description: &text})
}

// editTask saves p on the Task of target, or tells why it cannot. A rejected
// title keeps the prompt open; an edit that changes nothing just closes it.
func (a App) editTask(target board.EditTarget, p domain.TaskPatch) (App, tea.Cmd) {
	tb, ok := a.sprints.Taskboard()
	if !ok {
		a.prompt = nil
		return a, nil
	}
	edit, err := tb.EditTask(target, p)
	switch {
	case errors.Is(err, board.ErrNothingChanged):
		a.prompt = nil
		return a, nil
	case err != nil && a.prompt != nil:
		return a.promptRejected(err), nil
	case err != nil:
		a.status = append(a.status, statusMsg{text: err.Error(), hint: true})
		a.scrollBoard()
		return a, nil
	}
	a.prompt = nil
	return a.runEffect(edit, config.BoardTaskboard)
}

// editTaskCmd returns the command that saves edit. Like every PATCH it is
// never canceled, because the change takes effect on the server anyway.
func editTaskCmd(api Taiga, edit board.EditTask) tea.Cmd {
	return func() tea.Msg {
		task, err := api.PatchTask(context.Background(), edit.ID, edit.Version, edit.Patch)
		return taskEditedMsg{edit: edit, task: task, err: err}
	}
}

// taskEdited shows the edited Task, or tells why the edit failed and reloads
// the board if the failure asks for it.
func (a App) taskEdited(msg taskEditedMsg) (tea.Model, tea.Cmd) {
	if errors.Is(msg.err, taiga.ErrSessionExpired) {
		return a.sessionExpired(), nil
	}
	if f, failed := saveFailureOf(msg.err); failed {
		var eff board.Effect
		a = a.withTaskboard(func(tb board.Taskboard) board.Taskboard {
			tb, eff = tb.TaskNotEdited(msg.edit, f)
			return tb
		})
		a.status = append(a.status, saveFailure(msg.edit.Ref, msg.err))
		a.scrollBoard()
		return a.runEffect(eff, config.BoardTaskboard)
	}
	a = a.withTaskboard(func(tb board.Taskboard) board.Taskboard { return tb.TaskEdited(msg.edit, msg.task) })
	a.status = append(a.status, statusMsg{text: "Saved #" + strconv.Itoa(msg.edit.Ref), transient: true})
	a.scrollBoard()
	return a.loadDetail()
}

// editFailed tells why the Task with the given ref could not be edited.
func (a App) editFailed(ref int, err error) App {
	if errors.Is(err, taiga.ErrSessionExpired) {
		return a.sessionExpired()
	}
	a.status = append(a.status, statusMsg{text: "Couldn't edit #" + strconv.Itoa(ref) + ": " + reason(err), isErr: true, hint: true})
	a.scrollBoard()
	return a
}

// editInEditor writes initial to a temporary file, opens $VISUAL, $EDITOR or
// vi on it, and hands the edited text to done. The file is removed after.
func editInEditor(initial string, done func(string, error) tea.Msg) tea.Cmd {
	fail := func(err error) tea.Cmd { return func() tea.Msg { return done("", err) } }
	f, err := os.CreateTemp("", "taiga-tui-*.md")
	if err != nil {
		return fail(err)
	}
	path := f.Name()
	_, err = f.WriteString(initial)
	if err = cmp.Or(err, f.Close()); err != nil {
		_ = os.Remove(path)
		return fail(err)
	}
	editor := editorCommand(os.Getenv("VISUAL"), os.Getenv("EDITOR"))
	cmd := exec.Command(editor[0], append(editor[1:], path)...) //nolint:gosec // the Team Member chose the editor
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		defer func() { _ = os.Remove(path) }()
		if err != nil {
			return done("", err)
		}
		data, err := os.ReadFile(path)
		return done(string(data), err)
	})
}

// editorCommand returns the editor of $VISUAL or else $EDITOR, split into
// the program and its arguments, e.g. "code --wait". Without one it is vi.
func editorCommand(visual, editor string) []string {
	for _, e := range []string{visual, editor} {
		if fields := strings.Fields(e); len(fields) > 0 {
			return fields
		}
	}
	return []string{"vi"}
}
