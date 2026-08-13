package workflow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/axoflow/axoflow/internal/models"
)

// canonicalPlan is the subset of a plan's fields that participate in its
// content digest. The wire representation is stable across Go versions
// because we sort map keys via encoding/json and never emit runtime types.
// Any field affecting execution semantics MUST be included here; fields
// that describe presentation (Status, timestamps, IDs of transient objects)
// MUST NOT be included, or the digest will change with every save.
type canonicalPlan struct {
	Goal          string              `json:"goal"`
	RepoPath      string              `json:"repo_path"`
	RepoSummary   string              `json:"repo_summary"`
	Adapter       string              `json:"adapter"`
	NeedsApproval bool                `json:"needs_approval"`
	TargetModules []string            `json:"target_modules"`
	TargetPaths   []string            `json:"target_paths"`
	RiskNotes     []string            `json:"risk_notes"`
	Steps         []canonicalPlanStep `json:"steps"`
}

type canonicalPlanStep struct {
	Order       int    `json:"order"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Adapter     string `json:"adapter"`
	Command     string `json:"command"`
	TargetPath  string `json:"target_path"`
}

// ComputeDigest returns a hex-encoded SHA-256 of the canonical serialization
// of a plan's content. It is deterministic for identical inputs, is stable
// across process restarts, and does not depend on any field that changes
// during the plan's lifecycle (status, timestamps, approved_digest, etc).
//
// The runner uses this digest to prove at the enforcement point that the
// plan being executed is bit-identical to the one that was approved.
func ComputeDigest(p models.Plan) string {
	steps := make([]canonicalPlanStep, len(p.Steps))
	for i, s := range p.Steps {
		steps[i] = canonicalPlanStep{
			Order:       s.Order,
			Title:       s.Title,
			Description: s.Description,
			Adapter:     s.Adapter,
			Command:     s.Command,
			TargetPath:  s.TargetPath,
		}
	}
	// Copy slices to defensively avoid mutating caller data through the
	// canonical struct's aliasing.
	cp := canonicalPlan{
		Goal:          p.Goal,
		RepoPath:      p.RepoPath,
		RepoSummary:   p.RepoSummary,
		Adapter:       p.Adapter,
		NeedsApproval: p.NeedsApproval,
		TargetModules: append([]string(nil), p.TargetModules...),
		TargetPaths:   append([]string(nil), p.TargetPaths...),
		RiskNotes:     append([]string(nil), p.RiskNotes...),
		Steps:         steps,
	}
	buf, err := json.Marshal(cp)
	if err != nil {
		// json.Marshal on plain structs with only strings/ints/bools/slices
		// cannot fail; if this ever does, return a sentinel so callers can
		// still detect a mismatch rather than seeing an empty digest.
		return "digest_error"
	}
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}
