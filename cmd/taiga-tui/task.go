package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/zeckitoz/taiga-tui/internal/config"
	"github.com/zeckitoz/taiga-tui/internal/domain"
	"github.com/zeckitoz/taiga-tui/internal/session"
	"github.com/zeckitoz/taiga-tui/internal/taiga"
)

// taskAPI is the part of the Taiga client that the task subcommands need.
type taskAPI interface {
	Project(ctx context.Context, slug string) (domain.Project, error)
	UserStoryByRef(ctx context.Context, projectID int64, ref int) (domain.UserStory, error)
	CreateTask(ctx context.Context, t domain.NewTask) (domain.Task, error)
	TaskByRef(ctx context.Context, projectID int64, ref int) (domain.Task, error)
	DeleteTask(ctx context.Context, id int64) error
	CommentTask(ctx context.Context, id int64, version int, text string) (domain.Task, error)
	PatchTask(ctx context.Context, id int64, version int, p domain.TaskPatch) (domain.Task, error)
}

// runTaskCommand runs cmd, a task subcommand, with the stored login of the
// instance.
func runTaskCommand(cfg config.Config, sess *session.Manager, state config.State, warnings []config.Warning, stderr io.Writer, cmd func(context.Context) error) int {
	for _, w := range warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", w)
	}
	host := cfg.Host()
	err := loginHint(taiga.ErrSessionExpired, host, cfg.InstanceURL)
	if sess.Resume(state.Username) {
		err = loginHint(cmd(context.Background()), host, cfg.InstanceURL)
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
	p, err := findProject(ctx, api, args.Project)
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

// deleteTask deletes the Task of args after asking on stdin, unless args.Yes
// is set. Any answer but y or yes keeps the Task.
func deleteTask(ctx context.Context, api taskAPI, args config.DeleteTaskArgs, stdin io.Reader, stdout io.Writer) error {
	p, err := findProject(ctx, api, args.Project)
	if err != nil {
		return err
	}
	if !p.Permissions.DeleteTask {
		return fmt.Errorf("you don't have permission to delete tasks in %s", p.Name)
	}
	task, err := findTask(ctx, api, p, args.Task)
	if err != nil {
		return err
	}
	if !args.Yes && !confirm(stdin, stdout, fmt.Sprintf("Delete #%d %s?", task.Ref, task.Title)) {
		fmt.Fprintf(stdout, "Kept #%d.\n", task.Ref)
		return nil
	}
	if err := api.DeleteTask(ctx, task.ID); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Deleted #%d %s\n", task.Ref, task.Title)
	return nil
}

// commentTask comments the text of args on the Task of args.
func commentTask(ctx context.Context, api taskAPI, args config.CommentTaskArgs, stdout io.Writer) error {
	p, err := findProject(ctx, api, args.Project)
	if err != nil {
		return err
	}
	if !p.Permissions.CommentTask {
		return fmt.Errorf("you don't have permission to comment on tasks in %s", p.Name)
	}
	task, err := findTask(ctx, api, p, args.Task)
	if err != nil {
		return err
	}
	if _, err := api.CommentTask(ctx, task.ID, task.Version, args.Text); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Commented on #%d %s\n", task.Ref, task.Title)
	return nil
}

// editTask changes the title, description or Assignee of the Task of args.
func editTask(ctx context.Context, api taskAPI, args config.EditTaskArgs, stdout io.Writer) error {
	p, err := findProject(ctx, api, args.Project)
	if err != nil {
		return err
	}
	if !p.Permissions.ModifyTask {
		return fmt.Errorf("you don't have permission to change tasks in %s", p.Name)
	}
	patch := domain.TaskPatch{Title: args.Title, Description: args.Description}
	if args.Assignee != "" {
		i := slices.IndexFunc(p.Members, func(m domain.TeamMember) bool {
			return strings.EqualFold(m.Username, args.Assignee) || strings.EqualFold(m.FullName, args.Assignee)
		})
		if i < 0 {
			return fmt.Errorf("no member %q in %s, use a username or full name", args.Assignee, p.Name)
		}
		patch.Assignee = p.Members[i].ID
	}
	task, err := findTask(ctx, api, p, args.Task)
	if err != nil {
		return err
	}
	saved, err := api.PatchTask(ctx, task.ID, task.Version, patch)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Updated #%d %s\n", saved.Ref, saved.Title)
	return nil
}

// confirm asks question on stdout and reports whether the answer on stdin is
// y or yes. No answer is no.
func confirm(stdin io.Reader, stdout io.Writer, question string) bool {
	fmt.Fprint(stdout, question+" [y/N] ")
	answer, _ := bufio.NewReader(stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

// findProject returns the project with the given slug.
func findProject(ctx context.Context, api taskAPI, slug string) (domain.Project, error) {
	p, err := api.Project(ctx, slug)
	if errors.Is(err, taiga.ErrNotFound) {
		return domain.Project{}, fmt.Errorf("no project %q, use the slug from the project's URL", slug)
	}
	return p, err
}

// findTask returns the Task of p with the given ref.
func findTask(ctx context.Context, api taskAPI, p domain.Project, ref int) (domain.Task, error) {
	task, err := api.TaskByRef(ctx, p.ID, ref)
	if errors.Is(err, taiga.ErrNotFound) {
		return domain.Task{}, fmt.Errorf("no task #%d in %s", ref, p.Name)
	}
	return task, err
}

// loginHint tells how to log in if err is an expired or missing session.
func loginHint(err error, host, instanceURL string) error {
	if !errors.Is(err, taiga.ErrSessionExpired) {
		return err
	}
	return fmt.Errorf("not logged in to %s, or the login has expired: %w.\nRun 'taiga-tui --instance %s' and log in again", host, err, instanceURL)
}
