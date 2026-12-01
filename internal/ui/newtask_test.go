package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/zeckitoz/taiga-tui/internal/domain"
	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

// createdTask returns the Task of Sprint 4 with the given title in the fake.
func createdTask(t *testing.T, h *harness, title string) (domain.Task, bool) {
	t.Helper()
	c, err := h.taiga.Taskboard(t.Context(), webShop.ID, sprint4.ID)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(c.Tasks, func(task domain.Task) bool { return task.Title == title })
	if i < 0 {
		return domain.Task{}, false
	}
	return c.Tasks[i], true
}

func TestNOnAUserStoryCreatesATaskInItAndSelectsIt(t *testing.T) {
	h := onTaskboard(t, 120, 30) // #12 selected

	h.key("n")
	if !strings.Contains(words(h.plainView()), "New task in #12 Checkout with credit card") {
		t.Fatalf("no prompt:\n%s", h.plainView())
	}
	h.typeText("Write tests")
	h.key("enter")

	task, ok := createdTask(t, h, "Write tests")
	if !ok || task.UserStory != 501 || task.Sprint != sprint4.ID {
		t.Fatalf("stored %+v, %v", task, ok)
	}
	if selectedTaskboardRef(h) != task.Ref || strings.Contains(h.plainView(), "New task in") {
		t.Errorf("new Task not selected, or prompt stays:\n%s", h.plainView())
	}
}

func TestNOnATaskCreatesTheTaskInItsUserStory(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("j") // #31 of #12

	h.key("n")
	h.typeText("Error page")
	h.key("enter")

	if task, ok := createdTask(t, h, "Error page"); !ok || task.UserStory != 501 {
		t.Errorf("stored %+v, %v", task, ok)
	}
}

func TestEscCancelsTheNewTask(t *testing.T) {
	h := onTaskboard(t, 120, 30)

	h.key("n")
	h.typeText("Nope")
	h.key("esc")

	if h.taiga.Calls("CreateTask") != 0 || strings.Contains(h.plainView(), "New task in") {
		t.Errorf("not canceled:\n%s", h.plainView())
	}
}

func TestBlankTitleKeepsThePromptAndTellsWhy(t *testing.T) {
	h := onTaskboard(t, 120, 30)

	h.key("n")
	h.typeText("   ")
	h.key("enter")

	if h.taiga.Calls("CreateTask") != 0 || !strings.Contains(h.plainView(), "A task needs a title") || !strings.Contains(h.plainView(), "New task in") {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestNWithoutPermissionTellsWhy(t *testing.T) {
	api := newFake()
	p := webShop
	p.Permissions.AddTask = false
	api.SetProject(p)
	h := onTaskboardWith(t, api)

	h.key("n")

	if strings.Contains(h.plainView(), "New task in") || !strings.Contains(h.plainView(), "You don't have permission to add tasks") {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestFailedNewTaskIsShownInTheStatusLine(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.taiga.FailNext("CreateTask", &taiga.ServerError{Code: 500})

	h.key("n")
	h.typeText("Write tests")
	h.key("enter")

	if !strings.Contains(h.plainView(), "Couldn't create task") {
		t.Errorf("view:\n%s", h.plainView())
	}
}

func TestNewTaskPromptGolden(t *testing.T) {
	h := onTaskboard(t, 100, 24)

	h.key("n")
	h.typeText("Write tests")

	h.golden("taskboard_new_task")
}

func TestExpiredSessionDropsTheNewTaskPrompt(t *testing.T) {
	h := onTaskboard(t, 120, 30)
	h.key("n")
	h.typeText("Half typed")

	h.app = h.app.sessionExpired() // e.g. the result of an earlier save

	if h.app.newTask != nil {
		t.Error("the prompt survives the login dialog and comes back after logging in")
	}
}
