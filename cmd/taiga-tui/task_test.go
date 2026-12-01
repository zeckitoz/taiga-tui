package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/zeckitoz/taiga-tui/internal/config"
	"github.com/zeckitoz/taiga-tui/internal/domain"
	"github.com/zeckitoz/taiga-tui/internal/taiga"
	"github.com/zeckitoz/taiga-tui/internal/taiga/taigafake"
	"github.com/zeckitoz/taiga-tui/internal/ui"
)

var webShop = domain.Project{
	ProjectSummary: domain.ProjectSummary{ID: 7, Name: "Web Shop", Slug: "web-shop"},
	TaskStatuses:   []domain.Status{{ID: 201, Name: "New"}},
	Permissions:    domain.Permissions{AddTask: true},
}

func taskFake() *taigafake.Fake {
	f := taigafake.New(domain.TeamMember{ID: 42, Username: "alice"})
	f.AddProject(webShop,
		domain.UserStory{ID: 501, Ref: 12, Title: "Checkout with credit card", Sprint: 304},
		domain.UserStory{ID: 502, Ref: 15, Title: "Product search"},
	)
	return f
}

func TestTaskNewCreatesTheTaskInTheUserStoryAndItsSprint(t *testing.T) {
	f := taskFake()
	var out bytes.Buffer

	err := newTask(t.Context(), f, config.NewTaskArgs{Project: "web-shop", Story: 12, Title: "Write tests"}, &out)

	if err != nil {
		t.Fatal(err)
	}
	c, _ := f.Taskboard(t.Context(), 7, 304)
	if len(c.Tasks) != 1 || c.Tasks[0].UserStory != 501 || c.Tasks[0].Title != "Write tests" {
		t.Fatalf("stored %+v", c.Tasks)
	}
	if want := "Created #16 Write tests in #12 Checkout with credit card\n"; out.String() != want {
		t.Errorf("stdout %q, want %q", out.String(), want)
	}
}

func TestTaskNewInAUserStoryOutsideASprintCreatesItWithoutSprint(t *testing.T) {
	f := taskFake()

	err := newTask(t.Context(), f, config.NewTaskArgs{Project: "web-shop", Story: 15, Title: "Index"}, &bytes.Buffer{})

	if err != nil {
		t.Fatal(err)
	}
	if c, _ := f.Taskboard(t.Context(), 7, 0); len(c.Tasks) != 1 || c.Tasks[0].UserStory != 502 {
		t.Errorf("stored %+v", c.Tasks)
	}
}

func TestTaskNewExplainsWhatIsWrong(t *testing.T) {
	noPermission := webShop
	noPermission.Permissions = domain.Permissions{}
	tests := []struct {
		name    string
		project domain.Project
		args    config.NewTaskArgs
		want    string
	}{
		{name: "unknown project", project: webShop, args: config.NewTaskArgs{Project: "shop", Story: 12, Title: "x"},
			want: `no project "shop"`},
		{name: "unknown story", project: webShop, args: config.NewTaskArgs{Project: "web-shop", Story: 99, Title: "x"},
			want: "no user story #99 in Web Shop"},
		{name: "no permission", project: noPermission, args: config.NewTaskArgs{Project: "web-shop", Story: 12, Title: "x"},
			want: "you don't have permission to add tasks in Web Shop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := taskFake()
			f.SetProject(tt.project)

			err := newTask(t.Context(), f, tt.args, &bytes.Buffer{})

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if f.Calls("CreateTask") != 0 {
				t.Error("created a task anyway")
			}
		})
	}
}

func TestTaskNewWithoutLoginTellsHowToLogIn(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	stubTUI(t, func(ui.Deps) error { t.Error("task new started the TUI"); return nil })

	res := runWith(t, withInstance(dir), "task", "new", "--project", "web-shop", "--story", "12", "Write tests")

	if res.code != 1 || !strings.Contains(res.stderr, "not logged in to taiga.example.com") || !strings.Contains(res.stderr, "taiga-tui --instance https://taiga.example.com") {
		t.Errorf("exit %d, stderr %q", res.code, res.stderr)
	}
}

func TestTaskNewMapsAnExpiredSessionToTheLoginHint(t *testing.T) {
	err := loginHint(taiga.ErrSessionExpired, "taiga.example.com", "https://taiga.example.com")

	if err == nil || !strings.Contains(err.Error(), "log in again") || !errors.Is(err, taiga.ErrSessionExpired) {
		t.Errorf("got %v", err)
	}
}
