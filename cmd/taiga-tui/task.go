package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/zeckitoz/taiga-tui/internal/config"
	"github.com/zeckitoz/taiga-tui/internal/domain"
	"github.com/zeckitoz/taiga-tui/internal/session"
	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

// taskAPI is the part of the Taiga client that task new needs.
type taskAPI interface {
	Project(ctx context.Context, slug string) (domain.Project, error)
	UserStoryByRef(ctx context.Context, projectID int64, ref int) (domain.UserStory, error)
	CreateTask(ctx context.Context, t domain.NewTask) (domain.Task, error)
}

// runNewTask creates the Task of args with the stored login of the instance.
func runNewTask(cfg config.Config, sess *session.Manager, api taskAPI, state config.State, warnings []config.Warning, stdout, stderr io.Writer) int {
	for _, w := range warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", w)
	}
	host := cfg.Host()
	err := loginHint(taiga.ErrSessionExpired, host, cfg.InstanceURL)
	if sess.Resume(state.Username) {
		err = newTask(context.Background(), api, *cfg.NewTask, stdout)
		err = loginHint(err, host, cfg.InstanceURL)
	}
	if err != nil {
		fmt.Fprintf(stderr, "taiga-tui: %v\n", err)
		return 1
	}
	return 0
}

// newTask creates the Task of args in its User Story and the User Story's
// Sprint, and prints it.
func newTask(ctx context.Context, api taskAPI, args config.NewTaskArgs, stdout io.Writer) error {
	p, err := api.Project(ctx, args.Project)
	if errors.Is(err, taiga.ErrNotFound) {
		return fmt.Errorf("no project %q, use the slug from the project's URL", args.Project)
	}
	if err != nil {
		return err
	}
	if !p.Permissions.AddTask {
		return fmt.Errorf("you don't have permission to add tasks in %s", p.Name)
	}
	story, err := api.UserStoryByRef(ctx, p.ID, args.Story)
	if errors.Is(err, taiga.ErrNotFound) {
		return fmt.Errorf("no user story #%d in %s", args.Story, p.Name)
	}
	if err != nil {
		return err
	}
	task, err := api.CreateTask(ctx, domain.NewTask{Project: p.ID, Sprint: story.Sprint, UserStory: story.ID, Title: args.Title})
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Created #%d %s in #%d %s\n", task.Ref, task.Title, story.Ref, story.Title)
	return nil
}

// loginHint tells how to log in if err is an expired or missing session.
func loginHint(err error, host, instanceURL string) error {
	if !errors.Is(err, taiga.ErrSessionExpired) {
		return err
	}
	return fmt.Errorf("not logged in to %s, or the login has expired: %w.\nRun 'taiga-tui --instance %s' and log in again", host, err, instanceURL)
}
