package skills

import (
	"fmt"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/google/uuid"
)

type Manager struct {
	Store *db.Store
}

func New(store *db.Store) *Manager {
	return &Manager{Store: store}
}

func (m *Manager) SeedDefaults() error {
	defaults := []models.Skill{
		{
			ID:          uuid.New().String(),
			Name:        "code-review",
			Description: "Review code changes for quality, bugs, and style",
			Tags:        []string{"review", "quality"},
			Body:        "Review the following code changes. Check for bugs, style issues, performance concerns, and suggest improvements.",
			CreatedAt:   time.Now(),
		},
		{
			ID:          uuid.New().String(),
			Name:        "test-generation",
			Description: "Generate test cases for existing code",
			Tags:        []string{"testing", "generation"},
			Body:        "Generate comprehensive test cases for the specified code. Cover edge cases, error paths, and happy paths.",
			CreatedAt:   time.Now(),
		},
		{
			ID:          uuid.New().String(),
			Name:        "refactor",
			Description: "Suggest and apply code refactoring",
			Tags:        []string{"refactor", "quality"},
			Body:        "Analyze the code and suggest refactoring opportunities. Focus on readability, maintainability, and reducing complexity.",
			CreatedAt:   time.Now(),
		},
	}

	for _, sk := range defaults {
		if err := m.Store.SaveSkill(sk); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) List() ([]models.Skill, error) {
	return m.Store.ListSkills()
}

func FormatSkills(skills []models.Skill) string {
	if len(skills) == 0 {
		return "  No skills stored yet. Run 'axoflow init' to seed defaults.\n"
	}
	var b strings.Builder
	for _, sk := range skills {
		b.WriteString(fmt.Sprintf("  %-20s %s\n", sk.Name, sk.Description))
		if len(sk.Tags) > 0 {
			b.WriteString(fmt.Sprintf("  %-20s tags: %s\n", "", strings.Join(sk.Tags, ", ")))
		}
	}
	return b.String()
}
