package board_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/zeckitoz/taiga-tui/internal/board"
	"github.com/zeckitoz/taiga-tui/internal/domain"
)

func TestNewTaskGoesIntoTheSelectedUserStoryOrThatOfTheSelectedTask(t *testing.T) {
	login := board.NewTaskTarget{UserStory: 502, Ref: 15, Title: "Login"}
	tests := []struct {
		name string
		keys []func(board.Taskboard) board.Taskboard
		want board.NewTaskTarget
	}{
		{name: "User Story row", want: login},
		{name: "Task row", keys: []func(board.Taskboard) board.Taskboard{down}, want: login},
		{name: "group without User Story", keys: slices.Repeat([]func(board.Taskboard) board.Taskboard{down}, 6)},
		{name: "Task without User Story", keys: slices.Repeat([]func(board.Taskboard) board.Taskboard{down}, 7)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := press(newTaskboard(), tt.keys...).NewTaskTarget()

			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestNewTaskNeedsThePermissionToAddTasks(t *testing.T) {
	p := scrum
	p.Permissions.AddTask = false

	_, err := board.NewTaskboard(p, sprint, sprintContent, me).NewTaskTarget()

	if !errors.Is(err, board.ErrNoAddTaskPermission) {
		t.Errorf("got %v, want ErrNoAddTaskPermission", err)
	}
}

func TestCreateTaskReturnsTheEffectWithTheTrimmedTitle(t *testing.T) {
	target := board.NewTaskTarget{UserStory: 502, Ref: 15, Title: "Login"}

	got, err := newTaskboard().CreateTask(target, "  Write tests \n")

	if err != nil {
		t.Fatal(err)
	}
	want := board.CreateTask{Task: domain.NewTask{Project: 7, Sprint: 5, UserStory: 502, Title: "Write tests"}}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCreateTaskRejectsABlankTitle(t *testing.T) {
	_, err := newTaskboard().CreateTask(board.NewTaskTarget{}, " \t")

	if !errors.Is(err, board.ErrNoTitle) {
		t.Errorf("got %v, want ErrNoTitle", err)
	}
}

func TestTaskCreatedShowsAndSelectsTheTaskInItsExpandedUserStory(t *testing.T) {
	tb := press(newTaskboard(), toggle) // #15 collapsed
	create, _ := tb.CreateTask(board.NewTaskTarget{UserStory: 502}, "Logout")
	created := domain.Task{ID: 950, Ref: 50, Title: "Logout", Status: 21, UserStory: 502, Sprint: 5, TaskboardOrder: 99}

	tb, eff := tb.TaskCreated(create, created)

	want := []string{"US#15", "T#33", "T#50*", "US#12", "T#32", "T#31", "US#20", "none", "US-", "T#41", "T#40"}
	if got := refs(tb); !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if eff != (board.ReloadUserStory{ID: 502, Sprint: 5}) {
		t.Errorf("effect %#v, want reload of the User Story", eff)
	}
}

func TestTaskCreatedWithoutUserStoryJoinsTheGroupWithoutUserStory(t *testing.T) {
	c := domain.SprintContent{UserStories: sprintContent.UserStories[:1]}
	tb := board.NewTaskboard(scrum, sprint, c, me)
	create, _ := tb.CreateTask(board.NewTaskTarget{}, "Docs")

	tb, eff := tb.TaskCreated(create, domain.Task{ID: 950, Ref: 50, Title: "Docs", Status: 21, Sprint: 5})

	want := []string{"US#12", "none", "US-", "T#50*"}
	if got := refs(tb); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if eff != nil {
		t.Errorf("effect %#v, want none", eff)
	}
}

func TestTaskCreatedForAnotherSprintIsIgnored(t *testing.T) {
	tb := newTaskboard()
	create := board.CreateTask{Task: domain.NewTask{Project: 7, Sprint: 6, Title: "Elsewhere"}}

	got, eff := tb.TaskCreated(create, domain.Task{ID: 950, Ref: 50, Sprint: 6})

	if !slices.Equal(refs(got), refs(tb)) || eff != nil {
		t.Errorf("got %v with %#v, want the board unchanged", refs(got), eff)
	}
}
