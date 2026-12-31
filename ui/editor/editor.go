// Package editor edits text in the editor of the user.
package editor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Editor lets the user edit text, done gets the text as it was saved.
type Editor func(text string, done func(edited string, err error) tea.Msg) tea.Cmd

// instantClose is how soon an editor returns when it does not wait for its window to be closed.
const instantClose = time.Second

// WaitHint explains why there can be no changes, when the editor was only open for took.
func WaitHint(took time.Duration) string {
	if took >= instantClose {
		return ""
	}
	return ". An editor with its own window has to wait for it, such as EDITOR=\"code --wait\""
}

// Open edits text in $VISUAL, $EDITOR or else vi, as a file with the given name. ktea is suspended meanwhile.
func Open(name string) Editor {
	return func(text string, done func(string, error) tea.Msg) tea.Cmd {
		file, cleanup, err := write(name, text)
		if err != nil {
			return func() tea.Msg { return done("", err) }
		}
		return tea.ExecProcess(command(file), func(err error) tea.Msg {
			defer cleanup()
			return done(result(file, text, err))
		})
	}
}

// result is the text that was saved in file, exit is how the editor ended. Some editors report a failure although
// the text was saved: vi of macOS does after any mistake, such as a search without a match. So a failure only counts
// when the text is still the original.
func result(file, original string, exit error) (string, error) {
	edited, err := os.ReadFile(file)
	if err != nil {
		return "", errors.Join(exit, err)
	}
	if exit != nil && string(edited) == original {
		var status *exec.ExitError
		if errors.As(exit, &status) && status.ExitCode() == commandNotFound {
			return "", fmt.Errorf("%q was not found, set $EDITOR to your editor", userEditor())
		}
		return "", fmt.Errorf("%q ended with %w and saved no changes", userEditor(), exit)
	}
	return string(edited), nil
}

// commandNotFound is the exit code of a shell that cannot find the command.
const commandNotFound = 127

// write saves text in a directory of its own only the user can read, so that what editors leave next to
// the file, such as backups, is private and removed as well.
func write(name, text string) (file string, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "ktea-edit-*")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	file = filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return file, cleanup, nil
}

// userEditor is the command of the editor the user configured.
func userEditor() string {
	for _, env := range []string{"VISUAL", "EDITOR"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v
		}
	}
	return "vi"
}

func command(file string) *exec.Cmd {
	editor := userEditor()
	if runtime.GOOS == "windows" {
		args := append(strings.Fields(editor), file)
		return exec.Command(args[0], args[1:]...)
	}
	// through the shell as git does, the variable can hold arguments and quotes
	return exec.Command("sh", "-c", editor+` "$@"`, editor, file)
}
