// Package config resolves the user configuration from flags, environment
// variables and config.toml, with precedence flag > environment > file > default.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Environment variables read by Resolve.
const (
	EnvInstance  = "TAIGA_TUI_INSTANCE"
	EnvConfigDir = "TAIGA_TUI_CONFIG_DIR"
)

// FileName is the name of the user-owned config file inside the config directory.
const FileName = "config.toml"

const appName = "taiga-tui"

// Config is the resolved configuration.
type Config struct {
	// InstanceURL is the base URL of the Taiga instance, without trailing slash.
	InstanceURL string
	// ConfigDir is the absolute directory holding all files of the app.
	ConfigDir string
	// CheckUpdates enables the daily update check.
	CheckUpdates bool
	// ShowHelp is set by --help or -h.
	ShowHelp bool
	// ShowVersion is set by --version.
	ShowVersion bool
	// Logout is set by the logout subcommand.
	Logout bool
	// Debug is set by --debug and turns on the debug log.
	Debug bool
	// NewTask, DeleteTask, CommentTask and EditTask are set by the task
	// subcommands new, delete, comment and edit.
	NewTask     *NewTaskArgs
	DeleteTask  *DeleteTaskArgs
	CommentTask *CommentTaskArgs
	EditTask    *EditTaskArgs
}

// EditTaskArgs are the arguments of the task edit subcommand. An empty field
// keeps what it would change.
type EditTaskArgs struct {
	// Project is the slug of the project, Task the ref of the Task.
	Project string
	Task    int
	Title   string
	// Description is nil to keep it; it may point to "" to clear it.
	Description *string
	// Assignee is the username or full name of a Team Member.
	Assignee string
}

// CommentTaskArgs are the arguments of the task comment subcommand.
type CommentTaskArgs struct {
	// Project is the slug of the project, Task the ref of the Task.
	Project string
	Task    int
	Text    string
}

// DeleteTaskArgs are the arguments of the task delete subcommand.
type DeleteTaskArgs struct {
	// Project is the slug of the project, Task the ref of the Task.
	Project string
	Task    int
	// Yes deletes without asking.
	Yes bool
}

// NewTaskArgs are the arguments of the task new subcommand.
type NewTaskArgs struct {
	// Project is the slug of the project, Story the ref of the User Story.
	Project string
	Story   int
	Title   string
}

// Host returns the host of InstanceURL, e.g. "taiga.example.com". It
// names the instance in texts and in the keys of stored tokens.
func (c Config) Host() string {
	u, err := url.Parse(c.InstanceURL)
	if err != nil {
		return c.InstanceURL
	}
	return u.Host
}

// Warning is a non-fatal configuration problem meant for the status line.
type Warning string

// Resolve resolves the configuration from the command line arguments (without
// the program name) and the environment, read through getenv.
//
// An instance is required: without one from flag, environment or config.toml,
// the error is a *NoInstanceError. A missing config.toml is fine, and unknown keys in it become warnings.
// With --help or --version, config.toml is not read, so a broken file or
// environment never hides the help or the version. Only ConfigDir is resolved
// then, and it is empty if it cannot be determined.
func Resolve(args []string, getenv func(string) string) (Config, []Warning, error) {
	fl, err := parseFlags(args)
	if err != nil {
		return Config{}, nil, err
	}
	dir, err := configDir(fl.configDir, getenv)
	cfg := Config{
		ConfigDir:    dir,
		CheckUpdates: true,
		ShowHelp:     fl.help,
		ShowVersion:  fl.version,
		Logout:       fl.logout,
		Debug:        fl.debug,
		NewTask:      fl.newTask,
		DeleteTask:   fl.deleteTask,
		CommentTask:  fl.commentTask,
		EditTask:     fl.editTask,
	}
	if cfg.ShowHelp || cfg.ShowVersion {
		return cfg, nil, nil
	}
	if err != nil {
		return Config{}, nil, err
	}

	f, warnings, err := readFile(filepath.Join(dir, FileName))
	if err != nil {
		return Config{}, nil, err
	}
	if f.CheckUpdates != nil {
		cfg.CheckUpdates = *f.CheckUpdates
	}
	var instance, source string
	switch {
	case fl.instance != "":
		instance, source = fl.instance, "--instance"
	case getenv(EnvInstance) != "":
		instance, source = getenv(EnvInstance), EnvInstance
	case f.InstanceURL != nil:
		instance, source = *f.InstanceURL, "instance_url in "+FileName
	default:
		return Config{}, nil, &NoInstanceError{ConfigFile: filepath.Join(dir, FileName)}
	}
	cfg.InstanceURL, err = normalizeInstanceURL(instance)
	if err != nil {
		return Config{}, nil, fmt.Errorf("invalid instance URL from %s: %w", source, err)
	}
	return cfg, warnings, nil
}

// NoInstanceError reports that no Taiga instance is configured. There is no
// default, so the Team Member has to choose one.
type NoInstanceError struct {
	// ConfigFile is the path of the config.toml that may hold instance_url.
	ConfigFile string
}

func (e *NoInstanceError) Error() string {
	return fmt.Sprintf(`no Taiga instance configured.
Set one with --instance URL, the %s environment variable,
or instance_url in %s, e.g.
  taiga-tui --instance https://taiga.example.com`, EnvInstance, e.ConfigFile)
}

// UsageError reports invalid command line arguments.
type UsageError struct{ err error }

func (e *UsageError) Error() string { return e.err.Error() }

func (e *UsageError) Unwrap() error { return e.err }

type flags struct {
	instance    string
	configDir   string
	help        bool
	version     bool
	logout      bool
	debug       bool
	newTask     *NewTaskArgs
	deleteTask  *DeleteTaskArgs
	commentTask *CommentTaskArgs
	editTask    *EditTaskArgs
}

// taskFlags are the flags of the task subcommands.
type taskFlags struct {
	project         string
	story, task     int
	yes             bool
	title, assignee string
	// description is nil unless --description was given, maybe empty.
	description *string
}

// editing reports whether any flag of task edit is set.
func (tf taskFlags) editing() bool {
	return tf.title != "" || tf.assignee != "" || tf.description != nil
}

func parseFlags(args []string) (flags, error) {
	var fl flags
	fs := flag.NewFlagSet(appName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&fl.instance, "instance", "", "")
	fs.StringVar(&fl.configDir, "config-dir", "", "")
	fs.BoolVar(&fl.help, "help", false, "")
	fs.BoolVar(&fl.help, "h", false, "")
	fs.BoolVar(&fl.version, "version", false, "")
	fs.BoolVar(&fl.debug, "debug", false, "")
	var tf taskFlags
	fs.StringVar(&tf.project, "project", "", "")
	fs.IntVar(&tf.story, "story", 0, "")
	fs.IntVar(&tf.task, "task", 0, "")
	fs.BoolVar(&tf.yes, "yes", false, "")
	fs.StringVar(&tf.title, "title", "", "")
	fs.StringVar(&tf.assignee, "assignee", "", "")
	fs.Func("description", "", func(s string) error {
		tf.description = &s
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return flags{}, &UsageError{err: err}
	}
	// Flags may also follow the subcommand.
	switch {
	case fs.NArg() > 0 && fs.Arg(0) == "logout":
		fl.logout = true
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return flags{}, &UsageError{err: err}
		}
	case fs.NArg() > 0 && fs.Arg(0) == "task":
		if err := parseTask(fs, &tf, &fl); err != nil {
			return flags{}, &UsageError{err: err}
		}
		return fl, nil
	}
	if fs.NArg() > 0 {
		return flags{}, &UsageError{err: fmt.Errorf("unexpected argument %q", fs.Arg(0))}
	}
	if tf != (taskFlags{}) {
		return flags{}, &UsageError{err: errors.New("--project, --story, --task, --yes, --title, --description and --assignee only go with a task command")}
	}
	return fl, nil
}

// parseTask parses the task subcommand in the remaining arguments of fs into
// fl, with the task flags in tf.
func parseTask(fs *flag.FlagSet, tf *taskFlags, fl *flags) error {
	if fs.NArg() < 2 {
		return errors.New(`missing task command, want "task new", "task edit", "task delete" or "task comment"`)
	}
	cmd := fs.Arg(1)
	words, err := parseInterspersed(fs, fs.Args()[2:])
	if err != nil {
		return err
	}
	switch cmd {
	case "new":
		if tf.task != 0 || tf.yes || tf.editing() {
			return errors.New("task new takes --project, --story and a title")
		}
		args := NewTaskArgs{Project: tf.project, Story: tf.story, Title: strings.TrimSpace(strings.Join(words, " "))}
		if err := args.validate(); err != nil {
			return err
		}
		fl.newTask = &args
	case "delete":
		if tf.story != 0 || len(words) > 0 || tf.editing() {
			return errors.New("task delete takes --project, --task and --yes")
		}
		args := DeleteTaskArgs{Project: tf.project, Task: tf.task, Yes: tf.yes}
		if err := validateTaskRef(args.Project, args.Task, "delete"); err != nil {
			return err
		}
		fl.deleteTask = &args
	case "comment":
		if tf.story != 0 || tf.yes || tf.editing() {
			return errors.New("task comment takes --project, --task and the text")
		}
		args := CommentTaskArgs{Project: tf.project, Task: tf.task, Text: strings.TrimSpace(strings.Join(words, " "))}
		if err := validateTaskRef(args.Project, args.Task, "comment"); err != nil {
			return err
		}
		if args.Text == "" {
			return errors.New("task comment needs the text of the comment")
		}
		fl.commentTask = &args
	case "edit":
		if tf.story != 0 || tf.yes || len(words) > 0 {
			return errors.New("task edit takes --project, --task, --title, --description and --assignee")
		}
		args := EditTaskArgs{Project: tf.project, Task: tf.task, Title: strings.TrimSpace(tf.title), Description: tf.description, Assignee: tf.assignee}
		if err := validateTaskRef(args.Project, args.Task, "edit"); err != nil {
			return err
		}
		if !tf.editing() {
			return errors.New("task edit needs --title, --description or --assignee")
		}
		if tf.title != "" && args.Title == "" {
			return errors.New("task edit needs a --title that is not blank")
		}
		fl.editTask = &args
	default:
		return fmt.Errorf(`unknown task command %q, want "task new", "task edit", "task delete" or "task comment"`, cmd)
	}
	return nil
}

// validateTaskRef reports a missing project or Task ref of task cmd.
func validateTaskRef(project string, task int, cmd string) error {
	switch {
	case project == "":
		return fmt.Errorf("task %s needs --project with the project's slug", cmd)
	case task <= 0:
		return fmt.Errorf("task %s needs --task with the number of the task, e.g. --task 57", cmd)
	}
	return nil
}

// parseInterspersed parses args with fs, allowing flags between the other
// arguments, which it returns in order.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// validate reports the first missing or invalid argument of task new.
func (a NewTaskArgs) validate() error {
	switch {
	case a.Project == "":
		return errors.New("task new needs --project with the project's slug")
	case a.Story <= 0:
		return errors.New("task new needs --story with the number of the user story, e.g. --story 12")
	case a.Title == "":
		return errors.New("task new needs a title")
	}
	return nil
}

// configDir resolves the config directory: flag, then environment variable,
// then the platform default. The result is absolute.
func configDir(fromFlag string, getenv func(string) string) (string, error) {
	dir := fromFlag
	if dir == "" {
		dir = getenv(EnvConfigDir)
	}
	if dir == "" {
		return DefaultConfigDir(runtime.GOOS, getenv)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve config directory %q: %w", dir, err)
	}
	return abs, nil
}

// DefaultConfigDir returns the config directory used when neither --config-dir
// nor TAIGA_TUI_CONFIG_DIR is set: %AppData%\taiga-tui on Windows, and
// $XDG_CONFIG_HOME/taiga-tui, else ~/.config/taiga-tui, on every Unix including
// macOS.
func DefaultConfigDir(goos string, getenv func(string) string) (string, error) {
	if goos == "windows" {
		appData := getenv("AppData")
		if appData == "" {
			return "", errors.New("cannot determine the config directory: %AppData% is not set, use --config-dir")
		}
		return filepath.Join(appData, appName), nil
	}
	// The XDG Base Directory spec says relative paths are invalid and must be ignored.
	if xdg := getenv("XDG_CONFIG_HOME"); path.IsAbs(xdg) {
		return filepath.Join(xdg, appName), nil
	}
	home := getenv("HOME")
	if home == "" {
		return "", errors.New("cannot determine the config directory: $HOME is not set, use --config-dir")
	}
	return filepath.Join(home, ".config", appName), nil
}

func normalizeInstanceURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%q must start with https:// or http://", raw)
	}
	if u.Host == "" {
		return "", fmt.Errorf("%q has no host", raw)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// file mirrors config.toml. Pointers tell a missing key from a zero value.
type file struct {
	InstanceURL  *string `toml:"instance_url"`
	CheckUpdates *bool   `toml:"check_updates"`
}

// readFile decodes config.toml. A missing file yields an empty result.
func readFile(name string) (file, []Warning, error) {
	var f file
	data, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil, nil
	}
	if err != nil {
		return f, nil, fmt.Errorf("read %s: %w", name, err)
	}
	md, err := toml.Decode(string(data), &f)
	if err != nil {
		return f, nil, fmt.Errorf("parse %s: %w", name, err)
	}
	return f, unknownKeys(md.Undecoded()), nil
}

// unknownKeys turns undecoded keys into warnings. Keys inside an unknown table
// are not reported separately.
func unknownKeys(keys []toml.Key) []Warning {
	var warnings []Warning
	var reported []toml.Key
	for _, key := range keys {
		if slices.ContainsFunc(reported, func(parent toml.Key) bool { return isPrefix(parent, key) }) {
			continue
		}
		reported = append(reported, key)
		warnings = append(warnings, Warning(fmt.Sprintf("Unknown key %q in %s", key.String(), FileName)))
	}
	return warnings
}

func isPrefix(prefix, key toml.Key) bool {
	return len(prefix) <= len(key) && slices.Equal(prefix, key[:len(prefix)])
}
