package state

import (
	"github.com/axoflow/axoflow/internal/chat"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/semantic"
)

type AppState struct {
	Profile     *models.RepoProfile
	Graph       *models.ModuleGraph
	Memory      *models.RepoMemory
	Plans       []models.Plan
	Runs        []models.Run
	CurrentPlan *models.Plan
	CurrentRun  *models.Run
	Events      []models.Event

	// Semantic analysis
	SymbolGraph *semantic.SymbolGraph

	// Chat state
	ChatMessages []chat.ChatMessage

	// Selection indices
	SelectedModule int
	SelectedPlan   int
	SelectedRun    int
}

func New() *AppState {
	return &AppState{}
}

func (s *AppState) SetProfile(p models.RepoProfile) {
	s.Profile = &p
}

func (s *AppState) SetGraph(g models.ModuleGraph) {
	s.Graph = &g
}

func (s *AppState) SetMemory(m models.RepoMemory) {
	s.Memory = &m
}

func (s *AppState) SetCurrentPlan(p models.Plan) {
	s.CurrentPlan = &p
}

func (s *AppState) SetCurrentRun(r models.Run) {
	s.CurrentRun = &r
}

func (s *AppState) ModuleCount() int {
	if s.Graph == nil {
		return 0
	}
	return len(s.Graph.Modules)
}

func (s *AppState) NoteCount() int {
	if s.Memory == nil {
		return 0
	}
	return len(s.Memory.Notes)
}

func (s *AppState) PlanCount() int {
	return len(s.Plans)
}

func (s *AppState) RunCount() int {
	return len(s.Runs)
}

func (s *AppState) SelectedModuleNode() *models.ModuleNode {
	if s.Graph == nil || s.SelectedModule >= len(s.Graph.Modules) {
		return nil
	}
	return &s.Graph.Modules[s.SelectedModule]
}

func (s *AppState) SelectedPlanItem() *models.Plan {
	if s.SelectedPlan >= len(s.Plans) {
		return nil
	}
	return &s.Plans[s.SelectedPlan]
}

func (s *AppState) SelectedRunItem() *models.Run {
	if s.SelectedRun >= len(s.Runs) {
		return nil
	}
	return &s.Runs[s.SelectedRun]
}
