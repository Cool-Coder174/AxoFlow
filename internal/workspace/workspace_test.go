package workspace

import (
	"os"
	"testing"
)

func TestManagerNew(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.Count() != 1 {
		t.Fatalf("expected 1 workspace, got %d", m.Count())
	}
	if m.ActiveIdx != 0 {
		t.Fatalf("expected active index 0, got %d", m.ActiveIdx)
	}
	if m.ActivePath() == "" {
		t.Fatal("expected non-empty active path")
	}
}

func TestManagerAdd(t *testing.T) {
	m := New("")
	dir1 := t.TempDir()
	dir2 := t.TempDir()

	if err := m.Add(dir1); err != nil {
		t.Fatal(err)
	}
	if err := m.Add(dir2); err != nil {
		t.Fatal(err)
	}
	if m.Count() != 2 {
		t.Fatalf("expected 2 workspaces, got %d", m.Count())
	}

	// Duplicate add
	if err := m.Add(dir1); err == nil {
		t.Fatal("expected error for duplicate add")
	}

	// Invalid path
	if err := m.Add("/nonexistent/path/12345"); err == nil {
		t.Fatal("expected error for invalid path")
	}

	// File instead of dir
	f, _ := os.CreateTemp("", "wstest")
	f.Close()
	defer os.Remove(f.Name())
	if err := m.Add(f.Name()); err == nil {
		t.Fatal("expected error for file path")
	}
}

func TestManagerSelect(t *testing.T) {
	m := New("")
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	_ = m.Add(dir1)
	_ = m.Add(dir2)

	if err := m.Select(1); err != nil {
		t.Fatal(err)
	}
	if m.ActiveIdx != 1 {
		t.Fatalf("expected active index 1, got %d", m.ActiveIdx)
	}

	if err := m.Select(99); err == nil {
		t.Fatal("expected error for out of range")
	}
}

func TestManagerSelectByPath(t *testing.T) {
	m := New("")
	dir := t.TempDir()
	_ = m.Add(dir)

	if err := m.SelectByPath(dir); err != nil {
		t.Fatal(err)
	}
	if m.ActivePath() == "" {
		t.Fatal("expected active path")
	}

	if err := m.SelectByPath("/nonexistent"); err == nil {
		t.Fatal("expected error for nonexistent path")
	}
}

func TestManagerRemove(t *testing.T) {
	m := New("")
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	_ = m.Add(dir1)
	_ = m.Add(dir2)
	_ = m.Select(0)

	if err := m.Remove(0); err != nil {
		t.Fatal(err)
	}
	if m.Count() != 1 {
		t.Fatalf("expected 1 workspace, got %d", m.Count())
	}
}

func TestManagerAddAndSelect(t *testing.T) {
	m := New("")
	dir := t.TempDir()

	if err := m.AddAndSelect(dir); err != nil {
		t.Fatal(err)
	}
	if m.ActivePath() == "" {
		t.Fatal("expected active path after AddAndSelect")
	}

	// AddAndSelect existing path should just select it
	if err := m.AddAndSelect(dir); err != nil {
		t.Fatal(err)
	}
}

func TestManagerNames(t *testing.T) {
	m := New("")
	dir := t.TempDir()
	_ = m.Add(dir)

	names := m.Names()
	if len(names) != 1 {
		t.Fatalf("expected 1 name, got %d", len(names))
	}
	if names[0] == "" {
		t.Fatal("expected non-empty name")
	}
}
