package workflow

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// GitSnapshot captures the pieces of git state that matter for a plan's
// approval: the HEAD sha and whether the working tree is dirty. Any
// difference between the snapshot at approval time and at execution time
// means the plan was reasoned against a repository state that no longer
// exists, so the runner must refuse.
type GitSnapshot struct {
	Head  string
	Dirty bool
}

// SnapshotGit reads HEAD and dirty state from the working tree at root.
// If root is not a git repository it returns a zero-valued snapshot with
// nil error; callers may treat "no git" as its own signal but a non-git
// repository has no snapshot to bind against.
//
// The command is bounded to a short timeout so a hung git process does not
// stall approvals; a bounded context is layered on top of ctx for safety.
func SnapshotGit(ctx context.Context, root string) (GitSnapshot, error) {
	root = filepath.Clean(root)

	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if !isGitRepo(callCtx, root) {
		return GitSnapshot{}, nil
	}

	head, err := runGit(callCtx, root, "rev-parse", "HEAD")
	if err != nil {
		return GitSnapshot{}, err
	}
	status, err := runGit(callCtx, root, "status", "--porcelain")
	if err != nil {
		return GitSnapshot{Head: head}, err
	}
	return GitSnapshot{Head: head, Dirty: strings.TrimSpace(status) != ""}, nil
}

func isGitRepo(ctx context.Context, root string) bool {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "--git-dir")
	return cmd.Run() == nil
}

// runGit executes a git subcommand rooted at root and returns trimmed stdout.
// A missing git binary is surfaced as a distinct error so callers can decide
// whether to warn or fail; a git error (exit != 0) returns stderr embedded
// in the error for diagnostics.
func runGit(ctx context.Context, root string, args ...string) (string, error) {
	full := append([]string{"-C", root}, args...)
	out, err := exec.CommandContext(ctx, "git", full...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", errors.New("git " + strings.Join(full, " ") + ": " + strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
