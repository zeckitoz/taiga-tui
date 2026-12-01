package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

func TestCCommentsOnTheSelectedTask(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j") // #31

	h.key("c")
	if !strings.Contains(words(h.plainView()), "Comment on #31 Validate card number") {
		t.Fatalf("no prompt:\n%s", h.plainView())
	}
	h.typeText("Looks good")
	h.key("enter")

	if got := h.taiga.Comments(801); !slices.Equal(got, []string{"Looks good"}) {
		t.Errorf("comments %v", got)
	}
	if h.app.prompt != nil || !strings.Contains(h.plainView(), "Commented on #31") {
		t.Errorf("prompt stays, or no confirmation:\n%s", h.plainView())
	}
}

func TestACommentKeepsTheNextStatusChangeFromConflicting(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j")
	h.key("c")
	h.typeText("First")
	h.key("enter")

	pickStatus(h, "closed")

	if storedTask(t, h, 801).Status != 204 || strings.Contains(h.plainView(), "changed by someone else") {
		t.Errorf("status change after a comment failed:\n%s", h.plainView())
	}
}

func TestCOnAUserStoryDoesNothing(t *testing.T) {
	h := onTaskboard(t, 120, 30)

	h.key("c")

	if h.app.prompt != nil || len(h.app.status) != 0 {
		t.Errorf("prompt %v, status %+v", h.app.prompt != nil, h.app.status)
	}
}

func TestBlankCommentKeepsThePrompt(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j")
	h.key("c")

	h.key("enter")

	if h.app.prompt == nil || !strings.Contains(h.plainView(), "A comment needs text") || h.taiga.Calls("CommentTask") != 0 {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestCWithoutPermissionTellsWhy(t *testing.T) {
	api := newFake()
	p := webShop
	p.Permissions.CommentTask = false
	api.SetProject(p)
	h := onTaskboardWith(t, api)
	h.key("j")

	h.key("c")

	if h.app.prompt != nil || !strings.Contains(h.plainView(), "You don't have permission to comment on tasks") {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestFailedCommentIsShownInTheStatusLine(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.taiga.FailNext("CommentTask", &taiga.ServerError{Code: 500})
	h.key("j")
	h.key("c")
	h.typeText("Looks good")

	h.key("enter")

	if !strings.Contains(h.plainView(), "Couldn't comment on #31") {
		t.Errorf("view:\n%s", h.plainView())
	}
}
