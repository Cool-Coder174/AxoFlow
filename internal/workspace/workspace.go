package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Workspace represents a saved workspace path.
type Workspace struct {
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	AddedAt    time.Time `json:"added_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

// Manager handles workspace lifecycle: add, remove, select, persist.
type Manager struct {
	Workspaces []Workspace
	ActiveIdx  int
}

// New creates a manager initialized with the given workspace as active.
func New(initialPath string) *Manager {
	m := &Manager{ActiveIdx: -1}
	if initialPath != "" {
		m.Add(initialPath)
		m.ActiveIdx = 0
	}
	return m
}

// FromList creates a manager from a saved list of workspaces.
func FromList(workspaces []Workspace, activePath string) *Manager {
	m := &Manager{
		Workspaces: workspaces,
		ActiveIdx:  -1,
	}
	for i, ws := range m.Workspaces {
		if ws.Path == activePath {
			m.ActiveIdx = i
			break
		}
	}
	return m
}

// Add validates and adds a new workspace path.
func (m *Manager) Add(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("path not found: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("path is not a directory: %s", abs)
	}

	for _, ws := range m.Workspaces {
		if ws.Path == abs {
			return fmt.Errorf("workspace already exists: %s", abs)
		}
	}

	name := filepath.Base(abs)
	now := time.Now()
	m.Workspaces = append(m.Workspaces, Workspace{
		Path: abs, Name: name, AddedAt: now, LastUsedAt: now,
	})
	return nil
}

// Select makes the workspace at index active.
func (m *Manager) Select(idx int) error {
	if idx < 0 || idx >= len(m.Workspaces) {
		return fmt.Errorf("workspace index %d out of range", idx)
	}
	m.ActiveIdx = idx
	m.Workspaces[idx].LastUsedAt = time.Now()
	return nil
}

// SelectByPath finds and activates a workspace by path.
func (m *Manager) SelectByPath(path string) error {
	abs, _ := filepath.Abs(path)
	for i, ws := range m.Workspaces {
		if ws.Path == abs || ws.Path == path {
			return m.Select(i)
		}
	}
	return fmt.Errorf("workspace not found: %s", path)
}

// Active returns the active workspace, or nil.
func (m *Manager) Active() *Workspace {
	if m.ActiveIdx < 0 || m.ActiveIdx >= len(m.Workspaces) {
		return nil
	}
	return &m.Workspaces[m.ActiveIdx]
}

// ActivePath returns the active workspace path or empty string.
func (m *Manager) ActivePath() string {
	if ws := m.Active(); ws != nil {
		return ws.Path
	}
	return ""
}

// Remove deletes a workspace by index.
func (m *Manager) Remove(idx int) error {
	if idx < 0 || idx >= len(m.Workspaces) {
		return fmt.Errorf("index out of range")
	}
	m.Workspaces = append(m.Workspaces[:idx], m.Workspaces[idx+1:]...)
	if m.ActiveIdx == idx {
		m.ActiveIdx = -1
		if len(m.Workspaces) > 0 {
			m.ActiveIdx = 0
		}
	} else if m.ActiveIdx > idx {
		m.ActiveIdx--
	}
	return nil
}

// Count returns the number of workspaces.
func (m *Manager) Count() int {
	return len(m.Workspaces)
}

// Names returns display names for all workspaces.
func (m *Manager) Names() []string {
	names := make([]string, len(m.Workspaces))
	for i, ws := range m.Workspaces {
		names[i] = ws.Name
	}
	return names
}

// AddAndSelect adds a new workspace and immediately selects it.
func (m *Manager) AddAndSelect(path string) error {
	if err := m.Add(path); err != nil {
		// If already exists, just select it
		if selErr := m.SelectByPath(path); selErr != nil {
			return err
		}
		return nil
	}
	m.ActiveIdx = len(m.Workspaces) - 1
	return nil
}
