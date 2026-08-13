package adapters

import "fmt"

type Registry struct {
	adapters map[string]Adapter
	order    []string
}

func NewRegistry() *Registry {
	return &Registry{
		adapters: make(map[string]Adapter),
	}
}

func (r *Registry) Register(a Adapter) {
	r.adapters[a.Name()] = a
	r.order = append(r.order, a.Name())
}

func (r *Registry) Get(name string) (Adapter, error) {
	a, ok := r.adapters[name]
	if !ok {
		return nil, fmt.Errorf("adapter not found: %s", name)
	}
	return a, nil
}

func (r *Registry) All() []Adapter {
	var out []Adapter
	for _, name := range r.order {
		out = append(out, r.adapters[name])
	}
	return out
}

func (r *Registry) Available() []Adapter {
	var out []Adapter
	for _, name := range r.order {
		if r.adapters[name].Detect() {
			out = append(out, r.adapters[name])
		}
	}
	return out
}

func (r *Registry) Names() []string {
	return r.order
}

// DefaultRegistry returns the registry with adapters available in the MVP
// build. Non-MVP adapters (Claude Code, OpenCode) are intentionally not
// registered so the planner cannot select them and the TUI cannot present
// them as ready. They can be re-enabled in future phases once their
// process contracts are audited.
func DefaultRegistry() *Registry {
	reg := NewRegistry()
	reg.Register(NewCursorAgent())
	return reg
}
