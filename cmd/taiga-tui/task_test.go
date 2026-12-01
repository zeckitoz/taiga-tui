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

func deleteFake() *taigafake.Fake {
	f := taskFake()
	p := webShop
	p.Permissions.DeleteTask = true
	f.SetProject(p)
	f.SetTasks(7, domain.Task{ID: 801, Ref: 57, Title: "Write tests", UserStory: 501, Sprint: 304})
	return f
}

func TestTaskDeleteAsksAndDeletesOnYes(t *testing.T) {
	for _, answer := range []string{"y\n", "yes\n", "Y\n"} {
		f := deleteFake()
		var out bytes.Buffer

		err := deleteTask(t.Context(), f, config.DeleteTaskArgs{Project: "web-shop", Task: 57}, strings.NewReader(answer), &out)

		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Task(t.Context(), 801); !errors.Is(err, taiga.ErrNotFound) {
			t.Errorf("answer %q: not deleted", answer)
		}
		if want := "Delete #57 Write tests? [y/N] Deleted #57 Write tests\n"; out.String() != want {
			t.Errorf("stdout %q, want %q", out.String(), want)
		}
	}
}

func TestTaskDeleteKeepsTheTaskOnAnyOtherAnswer(t *testing.T) {
	for _, answer := range []string{"\n", "n\n", "", "nope\n"} {
		f := deleteFake()
		var out bytes.Buffer

		err := deleteTask(t.Context(), f, config.DeleteTaskArgs{Project: "web-shop", Task: 57}, strings.NewReader(answer), &out)

		if err != nil || f.Calls("DeleteTask") != 0 {
			t.Errorf("answer %q: err %v, %d deletes", answer, err, f.Calls("DeleteTask"))
		}
		if !strings.HasSuffix(out.String(), "Kept #57.\n") {
			t.Errorf("answer %q: stdout %q", answer, out.String())
		}
	}
}

func TestTaskDeleteWithYesDoesNotAsk(t *testing.T) {
	f := deleteFake()
	var out bytes.Buffer

	err := deleteTask(t.Context(), f, config.DeleteTaskArgs{Project: "web-shop", Task: 57, Yes: true}, strings.NewReader(""), &out)

	if err != nil || out.String() != "Deleted #57 Write tests\n" {
		t.Errorf("err %v, stdout %q", err, out.String())
	}
}

func TestTaskDeleteExplainsWhatIsWrong(t *testing.T) {
	tests := []struct {
		name string
		perm bool
		args config.DeleteTaskArgs
		want string
	}{
		{name: "unknown task", perm: true, args: config.DeleteTaskArgs{Project: "web-shop", Task: 99, Yes: true}, want: "no task #99 in Web Shop"},
		{name: "no permission", args: config.DeleteTaskArgs{Project: "web-shop", Task: 57, Yes: true}, want: "you don't have permission to delete tasks in Web Shop"},
		{name: "unknown project", perm: true, args: config.DeleteTaskArgs{Project: "shop", Task: 57, Yes: true}, want: `no project "shop"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := deleteFake()
			p := webShop
			p.Permissions.DeleteTask = tt.perm
			f.SetProject(p)

			err := deleteTask(t.Context(), f, tt.args, strings.NewReader(""), &bytes.Buffer{})

			if err == nil || !strings.Contains(err.Error(), tt.want) || f.Calls("DeleteTask") != 0 {
				t.Errorf("got %v with %d deletes, want %q", err, f.Calls("DeleteTask"), tt.want)
			}
		})
	}
}

func TestTaskCommentCommentsOnTheTask(t *testing.T) {
	f := deleteFake()
	p := webShop
	p.Permissions.CommentTask = true
	f.SetProject(p)
	var out bytes.Buffer

	err := commentTask(t.Context(), f, config.CommentTaskArgs{Project: "web-shop", Task: 57, Text: "Looks good"}, &out)

	if err != nil {
		t.Fatal(err)
	}
	if got := f.Comments(801); len(got) != 1 || got[0] != "Looks good" {
		t.Errorf("comments %v", got)
	}
	if want := "Commented on #57 Write tests\n"; out.String() != want {
		t.Errorf("stdout %q, want %q", out.String(), want)
	}
}

func TestTaskCommentNeedsThePermission(t *testing.T) {
	f := deleteFake()

	err := commentTask(t.Context(), f, config.CommentTaskArgs{Project: "web-shop", Task: 57, Text: "x"}, &bytes.Buffer{})

	if err == nil || !strings.Contains(err.Error(), "you don't have permission to comment on tasks in Web Shop") || f.Calls("CommentTask") != 0 {
		t.Errorf("got %v", err)
	}
}

func editFake() *taigafake.Fake {
	f := deleteFake()
	p := webShop
	p.Permissions.ModifyTask = true
	p.Members = []domain.TeamMember{{ID: 42, Username: "alice", FullName: "Alice Example"}, {ID: 43, Username: "bkoch", FullName: "Bea Koch"}}
	f.SetProject(p)
	return f
}

func TestTaskEditChangesWhatIsGiven(t *testing.T) {
	f := editFake()
	text := "Run the Luhn check."
	var out bytes.Buffer

	err := editTask(t.Context(), f, config.EditTaskArgs{Project: "web-shop", Task: 57, Title: "Luhn", Description: &text, Assignee: "Bea Koch"}, &out)

	if err != nil {
		t.Fatal(err)
	}
	got, _ := f.Task(t.Context(), 801)
	if got.Title != "Luhn" || got.Description != text || got.Assignee != 43 {
		t.Errorf("stored %+v", got)
	}
	if want := "Updated #57 Luhn\n"; out.String() != want {
		t.Errorf("stdout %q, want %q", out.String(), want)
	}
}

func TestTaskEditFindsTheAssigneeByUsername(t *testing.T) {
	f := editFake()

	if err := editTask(t.Context(), f, config.EditTaskArgs{Project: "web-shop", Task: 57, Assignee: "BKOCH"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Task(t.Context(), 801); got.Assignee != 43 {
		t.Errorf("stored %+v", got)
	}
}

func TestTaskEditExplainsWhatIsWrong(t *testing.T) {
	f := editFake()

	err := editTask(t.Context(), f, config.EditTaskArgs{Project: "web-shop", Task: 57, Assignee: "carla"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), `no member "carla" in Web Shop`) {
		t.Errorf("unknown member: %v", err)
	}
	p := webShop
	p.Permissions.ModifyTask = false
	f.SetProject(p)
	err = editTask(t.Context(), f, config.EditTaskArgs{Project: "web-shop", Task: 57, Title: "x"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "you don't have permission to change tasks in Web Shop") || f.Calls("PatchTask") != 0 {
		t.Errorf("no permission: %v", err)
	}
}
