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
	languages_json TEXT,
	frameworks_json TEXT,
	package_manager TEXT,
	build_cmd TEXT,
	test_cmd TEXT,
	lint_cmd TEXT,
	dev_cmd TEXT,
	is_monorepo INTEGER DEFAULT 0,
	top_files_json TEXT,
	fingerprint TEXT,
	scanned_at DATETIME DEFAULT CURRENT_TIMESTAMP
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
`

// --- Plans ---

func (s *Store) SavePlan(p models.Plan) error {
	stepsJSON, _ := json.Marshal(p.Steps)
	risksJSON, _ := json.Marshal(p.RiskNotes)
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO plans (id, goal, repo_path, repo_summary, steps_json, adapter, risk_notes_json, needs_approval, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Goal, p.RepoPath, p.RepoSummary, string(stepsJSON), p.Adapter,
		string(risksJSON), boolToInt(p.NeedsApproval), string(p.Status),
		p.CreatedAt.Format(time.RFC3339), p.UpdatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) GetPlan(id string) (models.Plan, error) {
	row := s.db.QueryRow(`SELECT id, goal, repo_path, repo_summary, steps_json, adapter, risk_notes_json, needs_approval, status, created_at, updated_at FROM plans WHERE id = ? OR id LIKE ?`, id, id+"%")
	return scanPlan(row)
}

func (s *Store) ListPlans(limit int) ([]models.Plan, error) {
	rows, err := s.db.Query(`SELECT id, goal, repo_path, repo_summary, steps_json, adapter, risk_notes_json, needs_approval, status, created_at, updated_at FROM plans ORDER BY created_at DESC LIMIT ?`, limit)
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
		INSERT OR REPLACE INTO runs (id, plan_id, adapter, status, started_at, ended_at, error)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.PlanID, r.Adapter, string(r.Status),
		r.StartedAt.Format(time.RFC3339), ended, r.Error,
	)
	return err
}

func (s *Store) GetRun(id string) (models.Run, error) {
	row := s.db.QueryRow(`SELECT id, plan_id, adapter, status, started_at, ended_at, error FROM runs WHERE id = ? OR id LIKE ?`, id, id+"%")
	return scanRun(row)
}

func (s *Store) ListRuns(limit int) ([]models.Run, error) {
	rows, err := s.db.Query(`SELECT id, plan_id, adapter, status, started_at, ended_at, error FROM runs ORDER BY started_at DESC LIMIT ?`, limit)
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
	topJSON, _ := json.Marshal(rp.TopFiles)
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO repo_profiles (id, path, name, is_git, languages_json, frameworks_json, package_manager, build_cmd, test_cmd, lint_cmd, dev_cmd, is_monorepo, top_files_json, fingerprint, scanned_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rp.ID, rp.Path, rp.Name, boolToInt(rp.IsGit),
		string(langsJSON), string(fwJSON), rp.PackageManager,
		rp.BuildCmd, rp.TestCmd, rp.LintCmd, rp.DevCmd,
		boolToInt(rp.IsMonorepo), string(topJSON), rp.Fingerprint,
		rp.ScannedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) GetRepoProfile(path string) (models.RepoProfile, error) {
	row := s.db.QueryRow(`SELECT id, path, name, is_git, languages_json, frameworks_json, package_manager, build_cmd, test_cmd, lint_cmd, dev_cmd, is_monorepo, top_files_json, fingerprint, scanned_at FROM repo_profiles WHERE path = ?`, path)
	return scanRepoProfile(row)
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
		json.Unmarshal([]byte(tagsJSON), &sk.Tags)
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
	var stepsJSON, risksJSON, createdStr, updatedStr string
	var needsApproval int
	var status string
	err := row.Scan(&p.ID, &p.Goal, &p.RepoPath, &p.RepoSummary, &stepsJSON, &p.Adapter, &risksJSON, &needsApproval, &status, &createdStr, &updatedStr)
	if err != nil {
		return p, err
	}
	json.Unmarshal([]byte(stepsJSON), &p.Steps)
	json.Unmarshal([]byte(risksJSON), &p.RiskNotes)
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
	err := row.Scan(&r.ID, &r.PlanID, &r.Adapter, &status, &startedStr, &endedStr, &errStr)
	if err != nil {
		return r, err
	}
	r.Status = models.RunStatus(status)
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
	var langsJSON, fwJSON, topJSON, scannedStr string
	err := row.Scan(&rp.ID, &rp.Path, &rp.Name, &isGit, &langsJSON, &fwJSON,
		&rp.PackageManager, &rp.BuildCmd, &rp.TestCmd, &rp.LintCmd, &rp.DevCmd,
		&isMono, &topJSON, &rp.Fingerprint, &scannedStr)
	if err != nil {
		return rp, err
	}
	rp.IsGit = isGit == 1
	rp.IsMonorepo = isMono == 1
	json.Unmarshal([]byte(langsJSON), &rp.Languages)
	json.Unmarshal([]byte(fwJSON), &rp.Frameworks)
	json.Unmarshal([]byte(topJSON), &rp.TopFiles)
	rp.ScannedAt, _ = time.Parse(time.RFC3339, scannedStr)
	return rp, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
