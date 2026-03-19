package tui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// computePathCompletions returns filesystem path completions for the given prefix.
func computePathCompletions(prefix string) []string {
	if prefix == "" {
		prefix = "."
	}

	// Expand ~ to home directory
	if strings.HasPrefix(prefix, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			prefix = home + prefix[1:]
		}
	}

	abs, err := filepath.Abs(prefix)
	if err != nil {
		return nil
	}

	// If the prefix itself is a directory, list its contents
	info, err := os.Stat(abs)
	if err == nil && info.IsDir() {
		entries, err := os.ReadDir(abs)
		if err != nil {
			return nil
		}
		var completions []string
		for _, entry := range entries {
			if entry.IsDir() {
				completions = append(completions, filepath.Join(abs, entry.Name()))
			}
		}
		sort.Strings(completions)
		return completions
	}

	// Otherwise, look at the parent directory and filter by prefix
	dir := filepath.Dir(abs)
	base := filepath.Base(abs)

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	baseLower := strings.ToLower(base)
	var completions []string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(strings.ToLower(entry.Name()), baseLower) {
			completions = append(completions, filepath.Join(dir, entry.Name()))
		}
	}

	sort.Strings(completions)
	return completions
}
