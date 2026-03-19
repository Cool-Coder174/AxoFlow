package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/google/uuid"
)

type Store struct {
	db       *db.Store
	repoPath string
}

func New(dbStore *db.Store, repoPath string) *Store {
	return &Store{db: dbStore, repoPath: repoPath}
}

// Refresh clears stale scan-generated notes, then re-records from the new graph.
// If archSummary is non-empty, it is used instead of the default template summary.
func (s *Store) Refresh(g models.ModuleGraph, profile models.RepoProfile, archSummary ...string) error {
	if err := s.db.ClearMemoryNotesByKind(s.repoPath, models.NoteModule); err != nil {
		return err
	}
	if err := s.db.ClearMemoryNotesByKind(s.repoPath, models.NoteRelationship); err != nil {
		return err
	}
	if err := s.db.ClearMemoryNotesByKind(s.repoPath, models.NoteDomain); err != nil {
		return err
	}

	if err := s.RecordModuleScan(g); err != nil {
		return err
	}
	if err := s.RecordDomainOverlaps(g); err != nil {
		return err
	}

	summary := ""
	if len(archSummary) > 0 && archSummary[0] != "" {
		summary = archSummary[0]
	} else {
		summary = graph.SummarizeArchitecture(g, nil)
	}
	return s.RecordArchitecture(summary)
}

func (s *Store) RecordModuleScan(g models.ModuleGraph) error {
	now := time.Now()
	for _, m := range g.Modules {
		note := models.MemoryNote{
			ID:        uuid.New().String(),
			RepoPath:  s.repoPath,
			Kind:      models.NoteModule,
			Subject:   m.Name,
			Body:      buildModuleNoteBody(m),
			ModuleID:  m.ID,
			Tags:      append([]string{string(m.Ecosystem)}, m.Tags...),
			Source:    "scan",
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := s.db.UpsertMemoryNoteBySubject(note); err != nil {
			return err
		}
	}

	for _, e := range g.Edges {
		if e.IsLocal {
			note := models.MemoryNote{
				ID:        uuid.New().String(),
				RepoPath:  s.repoPath,
				Kind:      models.NoteRelationship,
				Subject:   e.From + " → " + e.To,
				Body:      "Local dependency: " + e.Kind,
				Tags:      []string{"edge", e.Kind},
				Source:    "scan",
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := s.db.UpsertMemoryNoteBySubject(note); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Store) RecordDomainOverlaps(g models.ModuleGraph) error {
	overlaps := graph.DetectDomainOverlaps(g)
	now := time.Now()
	for _, o := range overlaps {
		modA := g.FindByName(o.ModuleA)
		modB := g.FindByName(o.ModuleB)
		note := models.MemoryNote{
			ID:        uuid.New().String(),
			RepoPath:  s.repoPath,
			Kind:      models.NoteDomain,
			Subject:   fmt.Sprintf("%s ↔ %s", o.ModuleA, o.ModuleB),
			Body:      fmt.Sprintf("Shared domain keywords: %s\nThese modules may have overlapping responsibilities.", strings.Join(o.SharedKW, ", ")),
			Tags:      append([]string{"overlap"}, o.SharedKW...),
			Source:    "inference",
			CreatedAt: now,
			UpdatedAt: now,
		}
		if modA != nil {
			note.ModuleID = modA.ID
		}
		if modB != nil {
			note.RelatedModuleID = modB.ID
		}
		if err := s.db.UpsertMemoryNoteBySubject(note); err != nil {
			return err
		}
	}
	return nil
}

func buildModuleNoteBody(m models.ModuleNode) string {
	var parts []string
	parts = append(parts, "path: "+m.Path)
	parts = append(parts, "ecosystem: "+string(m.Ecosystem))
	if m.Role != "" {
		parts = append(parts, "role: "+m.Role)
	}
	if m.Version != "" {
		parts = append(parts, "version: "+m.Version)
	}
	if m.Description != "" {
		parts = append(parts, "description: "+m.Description)
	}
	if m.BuildCmd != "" {
		parts = append(parts, "build: "+m.BuildCmd)
	}
	if m.TestCmd != "" {
		parts = append(parts, "test: "+m.TestCmd)
	}
	if len(m.DomainKeywords) > 0 {
		parts = append(parts, "domains: "+strings.Join(m.DomainKeywords, ", "))
	}
	if len(m.Dependencies) > 0 {
		parts = append(parts, "depends on: "+strings.Join(m.Dependencies, ", "))
	}
	if len(m.Dependents) > 0 {
		parts = append(parts, "depended on by: "+strings.Join(m.Dependents, ", "))
	}
	return strings.Join(parts, "\n")
}

func (s *Store) RecordArchitecture(summary string) error {
	now := time.Now()
	note := models.MemoryNote{
		ID:        uuid.New().String(),
		RepoPath:  s.repoPath,
		Kind:      models.NoteArchitecture,
		Subject:   "architecture",
		Body:      summary,
		Tags:      []string{"auto-generated"},
		Source:    "scan",
		CreatedAt: now,
		UpdatedAt: now,
	}
	return s.db.UpsertMemoryNoteBySubject(note)
}

func (s *Store) RecordRunResult(planGoal string, adapter string, success bool) error {
	now := time.Now()
	status := "success"
	if !success {
		status = "failed"
	}
	note := models.MemoryNote{
		ID:        uuid.New().String(),
		RepoPath:  s.repoPath,
		Kind:      models.NoteRunResult,
		Subject:   planGoal,
		Body:      "adapter: " + adapter + "\nresult: " + status,
		Tags:      []string{adapter, status},
		Source:    "run",
		CreatedAt: now,
		UpdatedAt: now,
	}
	return s.db.SaveMemoryNote(note)
}

func (s *Store) RecordCommand(cmd string, context string) error {
	now := time.Now()
	note := models.MemoryNote{
		ID:        uuid.New().String(),
		RepoPath:  s.repoPath,
		Kind:      models.NoteCommand,
		Subject:   cmd,
		Body:      context,
		Tags:      []string{"command"},
		Source:    "user",
		CreatedAt: now,
		UpdatedAt: now,
	}
	return s.db.UpsertMemoryNoteBySubject(note)
}

func (s *Store) RecordDomainNote(subject, body string, tags []string) error {
	now := time.Now()
	note := models.MemoryNote{
		ID:        uuid.New().String(),
		RepoPath:  s.repoPath,
		Kind:      models.NoteDomain,
		Subject:   subject,
		Body:      body,
		Tags:      tags,
		Source:    "user",
		CreatedAt: now,
		UpdatedAt: now,
	}
	return s.db.SaveMemoryNote(note)
}

func (s *Store) GetSnapshot() (models.RepoMemory, error) {
	notes, err := s.db.ListMemoryNotes(s.repoPath)
	if err != nil {
		return models.RepoMemory{}, err
	}

	mem := models.RepoMemory{
		RepoPath:      s.repoPath,
		SchemaVersion: models.MemorySchemaVersion,
		Notes:         notes,
	}

	moduleNames := make(map[string]bool)
	for _, n := range notes {
		switch n.Kind {
		case models.NoteCommand:
			mem.KnownCommands = append(mem.KnownCommands, n.Subject)
		case models.NoteRunResult:
			mem.PriorTargets = append(mem.PriorTargets, n.Subject)
		case models.NoteArchitecture:
			mem.ArchitectureSummary = n.Body
		case models.NoteModule:
			moduleNames[n.Subject] = true
		}
	}

	for name := range moduleNames {
		mem.ModuleNames = append(mem.ModuleNames, name)
	}

	profile, err := s.db.GetRepoProfile(s.repoPath)
	if err == nil {
		mem.Fingerprint = profile.Fingerprint
		mem.GitRemote = profile.GitRemote
		mem.LastScannedAt = profile.ScannedAt
		mem.Ecosystems = profile.Ecosystems
	}

	return mem, nil
}

func (s *Store) NotesForKind(kind models.NoteKind) ([]models.MemoryNote, error) {
	return s.db.ListMemoryNotesByKind(s.repoPath, kind)
}

func (s *Store) NotesForModule(moduleID string) ([]models.MemoryNote, error) {
	return s.db.ListMemoryNotesForModule(s.repoPath, moduleID)
}

func (s *Store) PriorSuccessfulAdapters() []string {
	notes, _ := s.db.ListMemoryNotesByKind(s.repoPath, models.NoteRunResult)
	seen := make(map[string]bool)
	var adapters []string
	for _, n := range notes {
		for _, tag := range n.Tags {
			if tag == "success" || tag == "failed" {
				continue
			}
			if !seen[tag] {
				seen[tag] = true
				adapters = append(adapters, tag)
			}
		}
	}
	return adapters
}

func (s *Store) SearchNotes(query string) []models.MemoryNote {
	notes, _ := s.db.ListMemoryNotes(s.repoPath)
	query = strings.ToLower(query)
	seen := make(map[string]bool)
	var results []models.MemoryNote
	for _, n := range notes {
		if seen[n.ID] {
			continue
		}
		if strings.Contains(strings.ToLower(n.Subject), query) ||
			strings.Contains(strings.ToLower(n.Body), query) {
			seen[n.ID] = true
			results = append(results, n)
			continue
		}
		for _, tag := range n.Tags {
			if strings.Contains(strings.ToLower(tag), query) {
				seen[n.ID] = true
				results = append(results, n)
				break
			}
		}
	}
	return results
}

// ExportSnapshot writes a JSON snapshot file alongside the database.
func (s *Store) ExportSnapshot(dir string) (string, error) {
	mem, err := s.GetSnapshot()
	if err != nil {
		return "", err
	}

	data, err := json.MarshalIndent(mem, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal snapshot: %w", err)
	}

	outPath := filepath.Join(dir, "memory-snapshot.json")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return "", fmt.Errorf("write snapshot: %w", err)
	}
	return outPath, nil
}

func FormatMemory(mem models.RepoMemory) string {
	var b strings.Builder
	b.WriteString("  Memory Pool\n")
	b.WriteString("  ───────────\n")
	b.WriteString("  repo: " + mem.RepoPath + "\n")
	if mem.Fingerprint != "" {
		b.WriteString("  fingerprint: " + mem.Fingerprint + "\n")
	}
	if mem.GitRemote != "" {
		b.WriteString("  remote: " + mem.GitRemote + "\n")
	}
	b.WriteString("  schema: v" + itoa(mem.SchemaVersion) + "\n")
	if !mem.LastScannedAt.IsZero() {
		b.WriteString("  last scan: " + mem.LastScannedAt.Format("2006-01-02 15:04") + "\n")
	}
	if len(mem.Ecosystems) > 0 {
		ecos := make([]string, len(mem.Ecosystems))
		for i, e := range mem.Ecosystems {
			ecos[i] = string(e)
		}
		b.WriteString("  ecosystems: " + strings.Join(ecos, ", ") + "\n")
	}
	if len(mem.ModuleNames) > 0 {
		b.WriteString("  modules: " + strings.Join(mem.ModuleNames, ", ") + "\n")
	}

	if mem.ArchitectureSummary != "" {
		b.WriteString("\n  Architecture:\n    " + strings.ReplaceAll(mem.ArchitectureSummary, "\n", "\n    ") + "\n")
	}

	counts := make(map[models.NoteKind]int)
	for _, n := range mem.Notes {
		counts[n.Kind]++
	}

	b.WriteString("\n  Notes:\n")
	for kind, count := range counts {
		b.WriteString("    " + string(kind) + ": " + strings.Repeat("█", min(count, 20)) + " (" + itoa(count) + ")\n")
	}

	if len(mem.KnownCommands) > 0 {
		b.WriteString("\n  Known Commands:\n")
		for _, cmd := range mem.KnownCommands {
			b.WriteString("    • " + cmd + "\n")
		}
	}

	if len(mem.PriorTargets) > 0 {
		b.WriteString("\n  Prior Targets:\n")
		for _, t := range mem.PriorTargets {
			b.WriteString("    • " + t + "\n")
		}
	}

	return b.String()
}

func FormatNotes(notes []models.MemoryNote) string {
	if len(notes) == 0 {
		return "  No notes recorded.\n"
	}
	var b strings.Builder
	for _, n := range notes {
		b.WriteString(fmt.Sprintf("  [%s] %s\n", n.Kind, n.Subject))
		if n.Body != "" {
			lines := strings.Split(n.Body, "\n")
			limit := 3
			if len(lines) < limit {
				limit = len(lines)
			}
			for _, line := range lines[:limit] {
				b.WriteString("    " + line + "\n")
			}
			if len(lines) > 3 {
				b.WriteString("    …\n")
			}
		}
		if n.ModuleID != "" {
			b.WriteString(fmt.Sprintf("    module: %s", n.ModuleID))
			if n.RelatedModuleID != "" {
				b.WriteString(fmt.Sprintf(" ↔ %s", n.RelatedModuleID))
			}
			b.WriteString("\n")
		}
		if n.Source != "" {
			b.WriteString(fmt.Sprintf("    source: %s\n", n.Source))
		}
		if len(n.Tags) > 0 {
			b.WriteString(fmt.Sprintf("    tags: %s\n", strings.Join(n.Tags, ", ")))
		}
		b.WriteString(fmt.Sprintf("    updated: %s\n", n.UpdatedAt.Format("2006-01-02 15:04")))
		b.WriteString("\n")
	}
	return b.String()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
