package ui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/domain"
)

// textPrompt asks for one line of text in a box over the Taskboard, for the
// purpose it was opened for.
type textPrompt struct {
	heading string
	input   textinput.Model
	purpose promptPurpose
}

// promptPurpose is what the text of a prompt is for: newTaskPurpose,
// commentPurpose or renamePurpose.
type promptPurpose interface{ isPromptPurpose() }

// newTaskPurpose takes the title of a new Task in target.
type newTaskPurpose struct{ target board.NewTaskTarget }

// commentPurpose takes a comment on the Task of target.
type commentPurpose struct{ target board.CommentTarget }

// renamePurpose takes the new title of the Task of target.
type renamePurpose struct{ target board.EditTarget }

func (newTaskPurpose) isPromptPurpose() {}
func (renamePurpose) isPromptPurpose()  {}
func (commentPurpose) isPromptPurpose() {}

func newTextPrompt(heading, placeholder string, purpose promptPurpose, w int) *textPrompt {
	p := &textPrompt{heading: heading, input: newField(), purpose: purpose}
	p.input.Prompt = "❯ "
	p.input.Placeholder = placeholder
	p.input.Focus()
	p.setWidth(w)
	return p
}

// keys is the footer while the prompt is open.
func (p textPrompt) keys() string {
	switch p.purpose.(type) {
	case commentPurpose:
		return "↵ send · esc cancel"
	case renamePurpose:
		return "↵ save · esc cancel"
	}
	return "↵ create · esc cancel"
}

// setWidth fits the input into the box of a board area w cells wide.
func (p *textPrompt) setWidth(w int) {
	boxW, _ := paletteBox(w, 0)
	// The prompt and the cursor take three cells.
	p.input.SetWidth(max(1, boxW-paletteFrame-3))
}

// view renders the box for a board area w cells wide.
func (p textPrompt) view(w int) string {
	boxW, _ := paletteBox(w, 0)
	inner := boxW - paletteFrame
	if inner <= 0 {
		return ""
	}
	lines := []string{fit(titleStyle.Render(p.heading), inner), fit(p.input.View(), inner)}
	return paletteStyle.Width(boxW).Render(strings.Join(lines, "\n"))
}

// updatePrompt handles msg while a prompt is open: enter submits the text,
// esc cancels, anything else edits it.
func (a App) updatePrompt(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			a.prompt = nil
			return a, nil
		case "enter":
			return a.submitPrompt()
		}
	}
	p := *a.prompt
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	a.prompt = &p
	return a, cmd
}

// submitPrompt hands the text to the purpose of the prompt. A rejected text,
// e.g. a blank one, keeps the prompt open.
func (a App) submitPrompt() (App, tea.Cmd) {
	text := a.prompt.input.Value()
	switch p := a.prompt.purpose.(type) {
	case newTaskPurpose:
		return a.createTask(p.target, text)
	case commentPurpose:
		return a.commentTask(p.target, text)
	case renamePurpose:
		return a.editTask(p.target, domain.TaskPatch{Title: text})
	}
	a.prompt = nil
	return a, nil
}

// promptRejected shows why the text of the prompt was rejected and keeps
// the prompt open.
func (a App) promptRejected(err error) App {
	a.status = append(a.status, statusMsg{text: err.Error(), hint: true})
	a.scrollBoard()
	return a
}
