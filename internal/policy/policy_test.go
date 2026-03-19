package policy

import (
	"testing"

	"github.com/axoflow/axoflow/internal/models"
)

func TestBlockDestructiveCommands(t *testing.T) {
	pol := models.Policy{BlockDestructive: true}

	tests := []struct {
		cmd     string
		blocked bool
	}{
		{"rm -rf /", true},
		{"git push --force", true},
		{"drop table users", true},
		{"go build ./...", false},
		{"npm test", false},
		{"echo hello", false},
	}

	for _, tt := range tests {
		result := CheckCommand(pol, tt.cmd)
		if result.Allowed == tt.blocked {
			t.Errorf("CheckCommand(%q): got allowed=%v, want blocked=%v", tt.cmd, result.Allowed, tt.blocked)
		}
	}
}

func TestCheckPathBlocklist(t *testing.T) {
	pol := models.Policy{
		BlockPaths: []string{".git", "node_modules", ".env"},
	}

	tests := []struct {
		path    string
		blocked bool
	}{
		{".git/config", true},
		{"node_modules/pkg/index.js", true},
		{".env", true},
		{"src/main.go", false},
		{"README.md", false},
	}

	for _, tt := range tests {
		result := CheckPath(pol, tt.path)
		if result.Allowed == tt.blocked {
			t.Errorf("CheckPath(%q): got allowed=%v, want blocked=%v", tt.path, result.Allowed, tt.blocked)
		}
	}
}

func TestCheckPathAllowlist(t *testing.T) {
	pol := models.Policy{
		AllowPaths: []string{"src/", "tests/"},
	}

	tests := []struct {
		path    string
		allowed bool
	}{
		{"src/main.go", true},
		{"tests/test_main.go", true},
		{"config/app.json", false},
		{".git/config", false},
	}

	for _, tt := range tests {
		result := CheckPath(pol, tt.path)
		if result.Allowed != tt.allowed {
			t.Errorf("CheckPath(%q): got allowed=%v, want %v", tt.path, result.Allowed, tt.allowed)
		}
	}
}
