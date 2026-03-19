package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"github.com/axoflow/axoflow/internal/models"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	d, err := sql.Open("sqlite", path+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	s := &Store{db: d}
	if err := s.migrate(); err != nil {
		d.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(schema)
	return err
}

const schema = `
CREATE TABLE IF NOT EXISTS plans (
	id TEXT PRIMARY KEY,
	goal TEXT NOT NULL,
	repo_path TEXT NOT NULL,
	repo_summary TEXT,
	steps_json TEXT,
	adapter TEXT,
	risk_notes_json TEXT,
	target_modules_json TEXT,
	needs_approval INTEGER DEFAULT 1,
	status TEXT DEFAULT 'draft',
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS runs (
	id TEXT PRIMARY KEY,
	plan_id TEXT NOT NULL,
	adapter TEXT,
	status TEXT DEFAULT 'pending',
	dry_run INTEGER DEFAULT 0,
	started_at DATETIME DEFAULT CURRENT_TIMESTAMP,
	ended_at DATETIME,
	error TEXT,
	FOREIGN KEY (plan_id) REFERENCES plans(id)
);

CREATE TABLE IF NOT EXISTS events (
	id TEXT PRIMARY KEY,
	run_id TEXT,
	plan_id TEXT,
	step_id TEXT,
	kind TEXT NOT NULL,
	message TEXT,
	data TEXT,
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS repo_profiles (
	id TEXT PRIMARY KEY,
	path TEXT NOT NULL UNIQUE,
	name TEXT,
	is_git INTEGER DEFAULT 0,
	git_remote TEXT DEFAULT '',
	languages_json TEXT,
	frameworks_json TEXT,
	ecosystems_json TEXT,
	package_manager TEXT,
	build_cmd TEXT,
	test_cmd TEXT,
	lint_cmd TEXT,
	dev_cmd TEXT,
	is_monorepo INTEGER DEFAULT 0,
	top_files_json TEXT,
	fingerprint TEXT,
	module_count INTEGER DEFAULT 0,
	scanned_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS modules (
	id TEXT PRIMARY KEY,
	repo_path TEXT NOT NULL,
	name TEXT NOT NULL,
	path TEXT NOT NULL,
	ecosystem TEXT,
	manifest_path TEXT,
	role TEXT,
	build_cmd TEXT,
	test_cmd TEXT,
	lint_cmd TEXT,
	dependencies_json TEXT,
	dependents_json TEXT,
	tags_json TEXT,
	domain_keywords_json TEXT,
	is_workspace INTEGER DEFAULT 0,
	version TEXT,
	description TEXT,
	scanned_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS module_edges (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	repo_path TEXT NOT NULL,
	from_module TEXT NOT NULL,
	to_module TEXT NOT NULL,
	kind TEXT,
	is_local INTEGER DEFAULT 0
);

CREATE TABLE IF NOT EXISTS memory_notes (
	id TEXT PRIMARY KEY,
	repo_path TEXT NOT NULL,
	kind TEXT NOT NULL,
	subject TEXT NOT NULL,
	body TEXT,
	module_id TEXT DEFAULT '',
	related_module_id TEXT DEFAULT '',
	tags_json TEXT,
	source TEXT DEFAULT '',
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS execution_results (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id TEXT,
	step_id TEXT,
	adapter_name TEXT,
	success INTEGER DEFAULT 0,
	exit_code INTEGER DEFAULT -1,
	stdout TEXT,
	stderr TEXT,
	dry_run INTEGER DEFAULT 0,
	duration_ms INTEGER DEFAULT 0,
	events_json TEXT,
	error TEXT,
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS skills (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	description TEXT,
	tags_json TEXT,
	body TEXT,
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_events_run ON events(run_id);
CREATE INDEX IF NOT EXISTS idx_events_plan ON events(plan_id);
CREATE INDEX IF NOT EXISTS idx_runs_plan ON runs(plan_id);
CREATE INDEX IF NOT EXISTS idx_modules_repo ON modules(repo_path);
CREATE INDEX IF NOT EXISTS idx_memory_repo ON memory_notes(repo_path);
CREATE INDEX IF NOT EXISTS idx_memory_kind ON memory_notes(kind);
CREATE INDEX IF NOT EXISTS idx_edges_repo ON module_edges(repo_path);
CREATE INDEX IF NOT EXISTS idx_exec_run ON execution_results(run_id);
`

// --- Plans ---

func (s *Store) SavePlan(p models.Plan) error {
	stepsJSON, _ := json.Marshal(p.Steps)
	risksJSON, _ := json.Marshal(p.RiskNotes)
	targetsJSON, _ := json.Marshal(p.TargetModules)
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO plans (id, goal, repo_path, repo_summary, steps_json, adapter, risk_notes_json, target_modules_json, needs_approval, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Goal, p.RepoPath, p.RepoSummary, string(stepsJSON), p.Adapter,
		string(risksJSON), string(targetsJSON), boolToInt(p.NeedsApproval), string(p.Status),
		p.CreatedAt.Format(time.RFC3339), p.UpdatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) GetPlan(id string) (models.Plan, error) {
	row := s.db.QueryRow(`SELECT id, goal, repo_path, repo_summary, steps_json, adapter, risk_notes_json, target_modules_json, needs_approval, status, created_at, updated_at FROM plans WHERE id = ? OR id LIKE ?`, id, id+"%")
	return scanPlan(row)
}

func (s *Store) ListPlans(limit int) ([]models.Plan, error) {
	rows, err := s.db.Query(`SELECT id, goal, repo_path, repo_summary, steps_json, adapter, risk_notes_json, target_modules_json, needs_approval, status, created_at, updated_at FROM plans ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var plans []models.Plan
	for rows.Next() {
		p, err := scanPlanRow(rows)
		if err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	return plans, nil
}

// --- Runs ---

func (s *Store) SaveRun(r models.Run) error {
	ended := ""
	if !r.EndedAt.IsZero() {
		ended = r.EndedAt.Format(time.RFC3339)
	}
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO runs (id, plan_id, adapter, status, dry_run, started_at, ended_at, error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.PlanID, r.Adapter, string(r.Status), boolToInt(r.DryRun),
		r.StartedAt.Format(time.RFC3339), ended, r.Error,
	)
	return err
}

func (s *Store) GetRun(id string) (models.Run, error) {
	row := s.db.QueryRow(`SELECT id, plan_id, adapter, status, dry_run, started_at, ended_at, error FROM runs WHERE id = ? OR id LIKE ?`, id, id+"%")
	return scanRun(row)
}

func (s *Store) ListRuns(limit int) ([]models.Run, error) {
	rows, err := s.db.Query(`SELECT id, plan_id, adapter, status, dry_run, started_at, ended_at, error FROM runs ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []models.Run
	for rows.Next() {
		r, err := scanRunRow(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	return runs, nil
}

// --- Events ---

func (s *Store) SaveEvent(e models.Event) error {
	_, err := s.db.Exec(`
		INSERT INTO events (id, run_id, plan_id, step_id, kind, message, data, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.RunID, e.PlanID, e.StepID, string(e.Kind), e.Message, e.Data,
		e.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) EventsForRun(runID string) ([]models.Event, error) {
	rows, err := s.db.Query(`SELECT id, run_id, plan_id, step_id, kind, message, data, created_at FROM events WHERE run_id = ? OR run_id LIKE ? ORDER BY created_at`, runID, runID+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []models.Event
	for rows.Next() {
		e, err := scanEventRow(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func (s *Store) RecentEvents(limit int) ([]models.Event, error) {
	rows, err := s.db.Query(`SELECT id, run_id, plan_id, step_id, kind, message, data, created_at FROM events ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []models.Event
	for rows.Next() {
		e, err := scanEventRow(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

// --- Repo Profiles ---

func (s *Store) SaveRepoProfile(rp models.RepoProfile) error {
	langsJSON, _ := json.Marshal(rp.Languages)
	fwJSON, _ := json.Marshal(rp.Frameworks)
	ecoJSON, _ := json.Marshal(rp.Ecosystems)
	topJSON, _ := json.Marshal(rp.TopFiles)
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO repo_profiles (id, path, name, is_git, git_remote, languages_json, frameworks_json, ecosystems_json, package_manager, build_cmd, test_cmd, lint_cmd, dev_cmd, is_monorepo, top_files_json, fingerprint, module_count, scanned_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rp.ID, rp.Path, rp.Name, boolToInt(rp.IsGit), rp.GitRemote,
		string(langsJSON), string(fwJSON), string(ecoJSON), rp.PackageManager,
		rp.BuildCmd, rp.TestCmd, rp.LintCmd, rp.DevCmd,
		boolToInt(rp.IsMonorepo), string(topJSON), rp.Fingerprint,
		rp.ModuleCount, rp.ScannedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) GetRepoProfile(path string) (models.RepoProfile, error) {
	row := s.db.QueryRow(`SELECT id, path, name, is_git, git_remote, languages_json, frameworks_json, ecosystems_json, package_manager, build_cmd, test_cmd, lint_cmd, dev_cmd, is_monorepo, top_files_json, fingerprint, module_count, scanned_at FROM repo_profiles WHERE path = ?`, path)
	return scanRepoProfile(row)
}

// --- Modules ---

func (s *Store) SaveModule(m models.ModuleNode, repoPath string) error {
	depsJSON, _ := json.Marshal(m.Dependencies)
	deptsJSON, _ := json.Marshal(m.Dependents)
	tagsJSON, _ := json.Marshal(m.Tags)
	dkJSON, _ := json.Marshal(m.DomainKeywords)
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO modules (id, repo_path, name, path, ecosystem, manifest_path, role, build_cmd, test_cmd, lint_cmd, dependencies_json, dependents_json, tags_json, domain_keywords_json, is_workspace, version, description, scanned_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, repoPath, m.Name, m.Path, string(m.Ecosystem), m.ManifestPath,
		m.Role, m.BuildCmd, m.TestCmd, m.LintCmd,
		string(depsJSON), string(deptsJSON), string(tagsJSON), string(dkJSON),
		boolToInt(m.IsWorkspace), m.Version, m.Description,
		time.Now().Format(time.RFC3339),
	)
	return err
}

func (s *Store) ListModules(repoPath string) ([]models.ModuleNode, error) {
	rows, err := s.db.Query(`SELECT id, name, path, ecosystem, manifest_path, role, build_cmd, test_cmd, lint_cmd, dependencies_json, dependents_json, tags_json, domain_keywords_json, is_workspace, version, description FROM modules WHERE repo_path = ? ORDER BY path`, repoPath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var modules []models.ModuleNode
	for rows.Next() {
		m, err := scanModuleRow(rows)
		if err != nil {
			return nil, err
		}
		modules = append(modules, m)
	}
	return modules, nil
}

func (s *Store) SaveModuleEdge(repoPath string, edge models.DependencyEdge) error {
	_, err := s.db.Exec(`INSERT INTO module_edges (repo_path, from_module, to_module, kind, is_local) VALUES (?, ?, ?, ?, ?)`,
		repoPath, edge.From, edge.To, edge.Kind, boolToInt(edge.IsLocal))
	return err
}

func (s *Store) ListModuleEdges(repoPath string) ([]models.DependencyEdge, error) {
	rows, err := s.db.Query(`SELECT from_module, to_module, kind, is_local FROM module_edges WHERE repo_path = ?`, repoPath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var edges []models.DependencyEdge
	for rows.Next() {
		var e models.DependencyEdge
		var isLocal int
		if err := rows.Scan(&e.From, &e.To, &e.Kind, &isLocal); err != nil {
			return nil, err
		}
		e.IsLocal = isLocal == 1
		edges = append(edges, e)
	}
	return edges, nil
}

func (s *Store) ClearModules(repoPath string) error {
	_, err := s.db.Exec(`DELETE FROM modules WHERE repo_path = ?`, repoPath)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM module_edges WHERE repo_path = ?`, repoPath)
	return err
}

func (s *Store) SaveModuleGraph(g models.ModuleGraph) error {
	if err := s.ClearModules(g.RepoPath); err != nil {
		return err
	}
	for _, m := range g.Modules {
		if err := s.SaveModule(m, g.RepoPath); err != nil {
			return err
		}
	}
	for _, e := range g.Edges {
		if err := s.SaveModuleEdge(g.RepoPath, e); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) LoadModuleGraph(repoPath string) (models.ModuleGraph, error) {
	modules, err := s.ListModules(repoPath)
	if err != nil {
		return models.ModuleGraph{}, err
	}
	edges, err := s.ListModuleEdges(repoPath)
	if err != nil {
		return models.ModuleGraph{}, err
	}
	return models.ModuleGraph{
		RepoPath: repoPath,
		Modules:  modules,
		Edges:    edges,
		ScanTime: time.Now(),
	}, nil
}

// --- Memory Notes ---

func (s *Store) SaveMemoryNote(n models.MemoryNote) error {
	tagsJSON, _ := json.Marshal(n.Tags)
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO memory_notes (id, repo_path, kind, subject, body, module_id, related_module_id, tags_json, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.RepoPath, string(n.Kind), n.Subject, n.Body,
		n.ModuleID, n.RelatedModuleID, string(tagsJSON), n.Source,
		n.CreatedAt.Format(time.RFC3339), n.UpdatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) UpsertMemoryNoteBySubject(n models.MemoryNote) error {
	var existingID string
	err := s.db.QueryRow(`SELECT id FROM memory_notes WHERE repo_path = ? AND kind = ? AND subject = ?`,
		n.RepoPath, string(n.Kind), n.Subject).Scan(&existingID)
	if err == nil {
		n.ID = existingID
	}
	return s.SaveMemoryNote(n)
}

func (s *Store) ListMemoryNotes(repoPath string) ([]models.MemoryNote, error) {
	rows, err := s.db.Query(`SELECT id, repo_path, kind, subject, body, module_id, related_module_id, tags_json, source, created_at, updated_at FROM memory_notes WHERE repo_path = ? ORDER BY updated_at DESC`, repoPath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var notes []models.MemoryNote
	for rows.Next() {
		n, err := scanMemoryNoteRow(rows)
		if err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, nil
}

func (s *Store) ListMemoryNotesByKind(repoPath string, kind models.NoteKind) ([]models.MemoryNote, error) {
	rows, err := s.db.Query(`SELECT id, repo_path, kind, subject, body, module_id, related_module_id, tags_json, source, created_at, updated_at FROM memory_notes WHERE repo_path = ? AND kind = ? ORDER BY updated_at DESC`, repoPath, string(kind))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var notes []models.MemoryNote
	for rows.Next() {
		n, err := scanMemoryNoteRow(rows)
		if err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, nil
}

func (s *Store) DeleteMemoryNote(id string) error {
	_, err := s.db.Exec(`DELETE FROM memory_notes WHERE id = ?`, id)
	return err
}

func (s *Store) ListMemoryNotesForModule(repoPath, moduleID string) ([]models.MemoryNote, error) {
	rows, err := s.db.Query(`SELECT id, repo_path, kind, subject, body, module_id, related_module_id, tags_json, source, created_at, updated_at FROM memory_notes WHERE repo_path = ? AND (module_id = ? OR related_module_id = ?) ORDER BY updated_at DESC`, repoPath, moduleID, moduleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var notes []models.MemoryNote
	for rows.Next() {
		n, err := scanMemoryNoteRow(rows)
		if err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, nil
}

func (s *Store) ClearMemoryNotesByKind(repoPath string, kind models.NoteKind) error {
	_, err := s.db.Exec(`DELETE FROM memory_notes WHERE repo_path = ? AND kind = ?`, repoPath, string(kind))
	return err
}

// --- Execution Results ---

func (s *Store) SaveExecutionResult(runID string, r models.AdapterExecutionResult) error {
	eventsJSON, _ := json.Marshal(r.Events)
	_, err := s.db.Exec(`
		INSERT INTO execution_results (run_id, step_id, adapter_name, success, exit_code, stdout, stderr, dry_run, duration_ms, events_json, error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		runID, r.StepID, r.AdapterName, boolToInt(r.Success), r.ExitCode,
		r.Stdout, r.Stderr, boolToInt(r.DryRun), r.Duration.Milliseconds(),
		string(eventsJSON), r.Error,
	)
	return err
}

func (s *Store) ExecutionResultsForRun(runID string) ([]models.AdapterExecutionResult, error) {
	rows, err := s.db.Query(`SELECT adapter_name, step_id, success, exit_code, stdout, stderr, dry_run, duration_ms, events_json, error FROM execution_results WHERE run_id = ? ORDER BY created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []models.AdapterExecutionResult
	for rows.Next() {
		var r models.AdapterExecutionResult
		var success, dryRun int
		var durationMS int64
		var eventsJSON string
		if err := rows.Scan(&r.AdapterName, &r.StepID, &success, &r.ExitCode, &r.Stdout, &r.Stderr, &dryRun, &durationMS, &eventsJSON, &r.Error); err != nil {
			return nil, err
		}
		r.Success = success == 1
		r.DryRun = dryRun == 1
		r.Duration = time.Duration(durationMS) * time.Millisecond
		_ = json.Unmarshal([]byte(eventsJSON), &r.Events)
		results = append(results, r)
	}
	return results, nil
}

// --- Skills ---

func (s *Store) SaveSkill(sk models.Skill) error {
	tagsJSON, _ := json.Marshal(sk.Tags)
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO skills (id, name, description, tags_json, body, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		sk.ID, sk.Name, sk.Description, string(tagsJSON), sk.Body,
		sk.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) ListSkills() ([]models.Skill, error) {
	rows, err := s.db.Query(`SELECT id, name, description, tags_json, body, created_at FROM skills ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var skills []models.Skill
	for rows.Next() {
		var sk models.Skill
		var tagsJSON string
		var createdStr string
		if err := rows.Scan(&sk.ID, &sk.Name, &sk.Description, &tagsJSON, &sk.Body, &createdStr); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tagsJSON), &sk.Tags)
		sk.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
		skills = append(skills, sk)
	}
	return skills, nil
}

// --- scan helpers ---

type scanner interface {
	Scan(dest ...any) error
}

func scanPlan(row scanner) (models.Plan, error) {
	var p models.Plan
	var stepsJSON, risksJSON, targetsJSON, createdStr, updatedStr string
	var needsApproval int
	var status string
	err := row.Scan(&p.ID, &p.Goal, &p.RepoPath, &p.RepoSummary, &stepsJSON, &p.Adapter, &risksJSON, &targetsJSON, &needsApproval, &status, &createdStr, &updatedStr)
	if err != nil {
		return p, err
	}
	_ = json.Unmarshal([]byte(stepsJSON), &p.Steps)
	_ = json.Unmarshal([]byte(risksJSON), &p.RiskNotes)
	_ = json.Unmarshal([]byte(targetsJSON), &p.TargetModules)
	p.NeedsApproval = needsApproval == 1
	p.Status = models.PlanStatus(status)
	p.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	p.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return p, nil
}

func scanPlanRow(rows *sql.Rows) (models.Plan, error) {
	return scanPlan(rows)
}

func scanRun(row scanner) (models.Run, error) {
	var r models.Run
	var status, startedStr, endedStr, errStr string
	var dryRun int
	err := row.Scan(&r.ID, &r.PlanID, &r.Adapter, &status, &dryRun, &startedStr, &endedStr, &errStr)
	if err != nil {
		return r, err
	}
	r.Status = models.RunStatus(status)
	r.DryRun = dryRun == 1
	r.StartedAt, _ = time.Parse(time.RFC3339, startedStr)
	if endedStr != "" {
		r.EndedAt, _ = time.Parse(time.RFC3339, endedStr)
	}
	r.Error = errStr
	return r, nil
}

func scanRunRow(rows *sql.Rows) (models.Run, error) {
	return scanRun(rows)
}

func scanEventRow(rows *sql.Rows) (models.Event, error) {
	var e models.Event
	var kind, createdStr string
	err := rows.Scan(&e.ID, &e.RunID, &e.PlanID, &e.StepID, &kind, &e.Message, &e.Data, &createdStr)
	if err != nil {
		return e, err
	}
	e.Kind = models.EventKind(kind)
	e.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	return e, nil
}

func scanRepoProfile(row scanner) (models.RepoProfile, error) {
	var rp models.RepoProfile
	var isGit, isMono int
	var langsJSON, fwJSON, ecoJSON, topJSON, scannedStr string
	err := row.Scan(&rp.ID, &rp.Path, &rp.Name, &isGit, &rp.GitRemote, &langsJSON, &fwJSON, &ecoJSON,
		&rp.PackageManager, &rp.BuildCmd, &rp.TestCmd, &rp.LintCmd, &rp.DevCmd,
		&isMono, &topJSON, &rp.Fingerprint, &rp.ModuleCount, &scannedStr)
	if err != nil {
		return rp, err
	}
	rp.IsGit = isGit == 1
	rp.IsMonorepo = isMono == 1
	_ = json.Unmarshal([]byte(langsJSON), &rp.Languages)
	_ = json.Unmarshal([]byte(fwJSON), &rp.Frameworks)
	_ = json.Unmarshal([]byte(ecoJSON), &rp.Ecosystems)
	_ = json.Unmarshal([]byte(topJSON), &rp.TopFiles)
	rp.ScannedAt, _ = time.Parse(time.RFC3339, scannedStr)
	return rp, nil
}

func scanModuleRow(rows *sql.Rows) (models.ModuleNode, error) {
	var m models.ModuleNode
	var eco string
	var depsJSON, deptsJSON, tagsJSON, dkJSON string
	var isWS int
	err := rows.Scan(&m.ID, &m.Name, &m.Path, &eco, &m.ManifestPath, &m.Role,
		&m.BuildCmd, &m.TestCmd, &m.LintCmd,
		&depsJSON, &deptsJSON, &tagsJSON, &dkJSON, &isWS, &m.Version, &m.Description)
	if err != nil {
		return m, err
	}
	m.Ecosystem = models.Ecosystem(eco)
	m.IsWorkspace = isWS == 1
	_ = json.Unmarshal([]byte(depsJSON), &m.Dependencies)
	_ = json.Unmarshal([]byte(deptsJSON), &m.Dependents)
	_ = json.Unmarshal([]byte(tagsJSON), &m.Tags)
	_ = json.Unmarshal([]byte(dkJSON), &m.DomainKeywords)
	return m, nil
}

func scanMemoryNoteRow(rows *sql.Rows) (models.MemoryNote, error) {
	var n models.MemoryNote
	var kind, tagsJSON, createdStr, updatedStr string
	err := rows.Scan(&n.ID, &n.RepoPath, &kind, &n.Subject, &n.Body,
		&n.ModuleID, &n.RelatedModuleID, &tagsJSON, &n.Source, &createdStr, &updatedStr)
	if err != nil {
		return n, err
	}
	n.Kind = models.NoteKind(kind)
	_ = json.Unmarshal([]byte(tagsJSON), &n.Tags)
	n.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	n.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return n, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
