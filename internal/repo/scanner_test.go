package repo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanDetectsGitRepo(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	profile, err := Scan(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !profile.IsGit {
		t.Error("expected IsGit to be true")
	}
}

func TestScanDetectsGoProject(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module test")
	writeTestFile(t, filepath.Join(dir, "go.sum"), "")
	writeTestFile(t, filepath.Join(dir, "main.go"), "package main")

	profile, err := Scan(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	found := false
	for _, lang := range profile.Languages {
		if lang == "Go" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected Go in languages, got %v", profile.Languages)
	}
	if profile.PackageManager != "go modules" {
		t.Errorf("expected 'go modules', got %q", profile.PackageManager)
	}
	if profile.BuildCmd != "go build ./..." {
		t.Errorf("expected 'go build ./...', got %q", profile.BuildCmd)
	}
}

func TestScanDetectsNodeProject(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), `{"dependencies":{"react":"18"}}`)
	writeTestFile(t, filepath.Join(dir, "package-lock.json"), "")
	writeTestFile(t, filepath.Join(dir, "tsconfig.json"), "{}")

	profile, err := Scan(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if profile.PackageManager != "npm" {
		t.Errorf("expected npm, got %q", profile.PackageManager)
	}

	foundTS := false
	for _, lang := range profile.Languages {
		if lang == "TypeScript" {
			foundTS = true
		}
	}
	if !foundTS {
		t.Errorf("expected TypeScript in languages, got %v", profile.Languages)
	}
}

func TestScanDetectsMonorepo(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "turbo.json"), "{}")
	if err := os.MkdirAll(filepath.Join(dir, "packages"), 0o755); err != nil {
		t.Fatal(err)
	}

	profile, err := Scan(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !profile.IsMonorepo {
		t.Error("expected monorepo detection")
	}
}

func TestScanInterestingFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"README.md", "Makefile", "Dockerfile", ".gitignore"} {
		writeTestFile(t, filepath.Join(dir, f), "")
	}

	profile, err := Scan(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(profile.TopFiles) < 3 {
		t.Errorf("expected at least 3 top files, got %d: %v", len(profile.TopFiles), profile.TopFiles)
	}
}

func TestStableFingerprint(t *testing.T) {
	names := []string{"go.mod", "main.go", "README.md"}
	fp := stableFingerprint("/test/dir", names, "")
	if len(fp) != 16 {
		t.Errorf("expected 16-char fingerprint, got %d: %s", len(fp), fp)
	}
	fp2 := stableFingerprint("/test/dir", names, "")
	if fp != fp2 {
		t.Error("fingerprint should be stable across calls")
	}
	fpWithRemote := stableFingerprint("/test/dir", names, "git@github.com:user/repo.git")
	if fpWithRemote == fp {
		t.Error("fingerprint with remote should differ from without")
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
