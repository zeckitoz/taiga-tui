package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

func TestDAsksBeforeDeletingTheSelectedTask(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j") // #31 Validate card number

	h.key("d")

	if !strings.Contains(h.plainView(), "Delete #31 Validate card number? y/n") || h.taiga.Calls("DeleteTask") != 0 {
		t.Fatalf("no question, or deleted without asking:\n%s", h.plainView())
	}
	h.key("y")

	if _, err := h.taiga.Task(t.Context(), 801); !errors.Is(err, taiga.ErrNotFound) {
		t.Errorf("not deleted: %v", err)
	}
	if strings.Contains(h.plainView(), "Validate card number") || selectedTaskboardRef(h) != 32 {
		t.Errorf("row stays, or the next row is not selected:\n%s", h.plainView())
	}
}

func TestAnyOtherKeyKeepsTheTask(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j")
	h.key("d")

	h.key("n")

	if h.taiga.Calls("DeleteTask") != 0 || strings.Contains(h.plainView(), "Delete #31") || h.app.newTask != nil {
		t.Errorf("deleted, the question stays, or n was taken as a new key:\n%s", h.plainView())
	}
}

func TestDOnAUserStoryDoesNothing(t *testing.T) {
	h := onTaskboard(t, 120, 30)

	h.key("d")

	if h.app.askedDelete != nil || len(h.app.status) != 0 {
		t.Errorf("asked %+v, status %+v", h.app.askedDelete, h.app.status)
	}
}

func TestDWithoutPermissionTellsWhy(t *testing.T) {
	api := newFake()
	p := webShop
	p.Permissions.DeleteTask = false
	api.SetProject(p)
	h := onTaskboardWith(t, api)
	h.key("j")

	h.key("d")

	if h.app.askedDelete != nil || !strings.Contains(h.plainView(), "You don't have permission to delete tasks") {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestFailedDeleteKeepsTheTaskAndTellsWhy(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.taiga.FailNext("DeleteTask", &taiga.ServerError{Code: 500})
	h.key("j")
	h.key("d")

	h.key("y")

	if !strings.Contains(h.plainView(), "Couldn't delete #31") || !strings.Contains(h.plainView(), "Validate card number") {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestDeletingATaskThatIsAlreadyGoneRemovesIt(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.taiga.FailNext("DeleteTask", taiga.ErrNotFound)
	h.key("j")
	h.key("d")

	h.key("y")

	if strings.Contains(h.plainView(), "Validate card number") || strings.Contains(h.plainView(), "Couldn't delete") {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestExpiredSessionDropsTheDeleteQuestion(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j")
	h.key("d")

	h.app = h.app.sessionExpired()

	if h.app.askedDelete != nil {
		t.Error("the question survives the login dialog")
	}
}
