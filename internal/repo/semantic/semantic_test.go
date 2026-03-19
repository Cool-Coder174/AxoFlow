package semantic

import (
	"testing"

	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/introspect"
)

func TestBuildEmptyGraph(t *testing.T) {
	sg := Build(nil, nil)
	if sg == nil {
		t.Fatal("expected non-nil graph")
	}
	if len(sg.Symbols) != 0 {
		t.Errorf("expected 0 symbols, got %d", len(sg.Symbols))
	}
}

func TestBuildWithModules(t *testing.T) {
	introspections := map[string]*introspect.ModuleIntrospection{
		"pkg/auth": {
			ModulePath: "pkg/auth",
			Language:   "go",
			ExportedSymbols: []introspect.SymbolInfo{
				{Name: "Authenticate", Kind: "function", IsExported: true},
				{Name: "User", Kind: "struct", IsExported: true},
				{Name: "AuthProvider", Kind: "interface", IsExported: true},
			},
			AllImports: []string{"fmt", "pkg/models"},
			Packages:   []string{"auth"},
		},
		"pkg/models": {
			ModulePath: "pkg/models",
			Language:   "go",
			ExportedSymbols: []introspect.SymbolInfo{
				{Name: "User", Kind: "struct", IsExported: true},
				{Name: "Session", Kind: "struct", IsExported: true},
			},
			AllImports: []string{"time"},
			Packages:   []string{"models"},
		},
		"pkg/api": {
			ModulePath: "pkg/api",
			Language:   "go",
			ExportedSymbols: []introspect.SymbolInfo{
				{Name: "Handler", Kind: "struct", IsExported: true},
			},
			AllImports: []string{"pkg/auth", "pkg/models", "net/http"},
			Packages:   []string{"api"},
		},
	}

	graph := &models.ModuleGraph{
		Modules: []models.ModuleNode{
			{Name: "pkg/auth", Path: "pkg/auth", Ecosystem: models.EcosystemGo},
			{Name: "pkg/models", Path: "pkg/models", Ecosystem: models.EcosystemGo},
			{Name: "pkg/api", Path: "pkg/api", Ecosystem: models.EcosystemGo},
		},
	}

	sg := Build(introspections, graph)

	if len(sg.Symbols) != 6 {
		t.Errorf("expected 6 symbols, got %d", len(sg.Symbols))
	}

	if len(sg.Packages) != 3 {
		t.Errorf("expected 3 packages, got %d", len(sg.Packages))
	}

	// Check cross-module references
	apiRefs := sg.ReferencesFrom("pkg/api")
	if len(apiRefs) == 0 {
		t.Error("expected references from pkg/api")
	}

	// Check exports
	authExports := sg.ExportsOf("pkg/auth")
	if len(authExports) != 3 {
		t.Errorf("expected 3 auth exports, got %d", len(authExports))
	}

	// Check symbol lookup
	users := sg.FindSymbol("User")
	if len(users) != 2 {
		t.Errorf("expected 2 User symbols, got %d", len(users))
	}
}

func TestSummary(t *testing.T) {
	sg := Build(nil, nil)
	s := sg.Summary()
	if s == "" {
		t.Fatal("expected non-empty summary")
	}
}

func TestReferencesTo(t *testing.T) {
	sg := &SymbolGraph{
		References: []Reference{
			{FromModule: "a", ToModule: "b", Kind: "import"},
			{FromModule: "c", ToModule: "b", Kind: "import"},
			{FromModule: "a", ToModule: "c", Kind: "import"},
		},
	}
	refs := sg.ReferencesTo("b")
	if len(refs) != 2 {
		t.Errorf("expected 2 refs to b, got %d", len(refs))
	}
}
