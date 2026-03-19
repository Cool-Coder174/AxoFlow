package policy

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/axoflow/axoflow/internal/models"
)

var destructivePatterns = []string{
	"rm -rf", "rm -r", "rmdir", "del /s", "format",
	"drop table", "drop database", "truncate",
	"git push --force", "git reset --hard",
}

func DefaultPolicy() models.Policy {
	return models.Policy{
		RequireApproval:  true,
		BlockDestructive: true,
		LocalOnly:        true,
		AllowPaths:       []string{},
		BlockPaths:       []string{".git", "node_modules", ".env"},
		Rules: []models.PolicyRule{
			{ID: "approve-writes", Name: "Require approval before writes", Description: "All file writes require explicit approval", Enforce: true},
			{ID: "block-destructive", Name: "Block destructive commands", Description: "Prevent rm -rf, git push --force, etc.", Enforce: true},
			{ID: "local-only", Name: "Local-only mode", Description: "No network calls to external services", Enforce: true},
		},
	}
}

type CheckResult struct {
	Allowed bool
	Reason  string
}

func CheckCommand(pol models.Policy, cmd string) CheckResult {
	if pol.BlockDestructive {
		cmdLower := strings.ToLower(cmd)
		for _, pattern := range destructivePatterns {
			if strings.Contains(cmdLower, pattern) {
				return CheckResult{
					Allowed: false,
					Reason:  fmt.Sprintf("blocked destructive command pattern: %s", pattern),
				}
			}
		}
	}
	return CheckResult{Allowed: true}
}

func CheckPath(pol models.Policy, path string) CheckResult {
	normalized := filepath.ToSlash(path)

	for _, blocked := range pol.BlockPaths {
		if strings.Contains(normalized, blocked) {
			return CheckResult{
				Allowed: false,
				Reason:  fmt.Sprintf("path is in blocklist: %s", blocked),
			}
		}
	}

	if len(pol.AllowPaths) > 0 {
		allowed := false
		for _, ap := range pol.AllowPaths {
			if strings.HasPrefix(normalized, ap) {
				allowed = true
				break
			}
		}
		if !allowed {
			return CheckResult{
				Allowed: false,
				Reason:  "path not in allowlist",
			}
		}
	}

	return CheckResult{Allowed: true}
}

func FormatPolicy(pol models.Policy) string {
	var b strings.Builder
	b.WriteString("  Policy Configuration\n")
	b.WriteString("  ────────────────────\n")
	b.WriteString(fmt.Sprintf("  Require approval:  %s\n", boolLabel(pol.RequireApproval)))
	b.WriteString(fmt.Sprintf("  Block destructive: %s\n", boolLabel(pol.BlockDestructive)))
	b.WriteString(fmt.Sprintf("  Local-only mode:   %s\n", boolLabel(pol.LocalOnly)))

	if len(pol.AllowPaths) > 0 {
		b.WriteString(fmt.Sprintf("  Allow paths:       %s\n", strings.Join(pol.AllowPaths, ", ")))
	}
	if len(pol.BlockPaths) > 0 {
		b.WriteString(fmt.Sprintf("  Block paths:       %s\n", strings.Join(pol.BlockPaths, ", ")))
	}

	if len(pol.Rules) > 0 {
		b.WriteString("\n  Rules:\n")
		for _, rule := range pol.Rules {
			status := "✓ enforced"
			if !rule.Enforce {
				status = "○ advisory"
			}
			b.WriteString(fmt.Sprintf("    [%s] %s\n", status, rule.Name))
			b.WriteString(fmt.Sprintf("             %s\n", rule.Description))
		}
	}

	return b.String()
}

func boolLabel(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
