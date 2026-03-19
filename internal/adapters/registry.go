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

func DefaultRegistry() *Registry {
	reg := NewRegistry()
	reg.Register(NewCursorCLI())
	reg.Register(NewClaudeCode())
	reg.Register(NewOpenCode())
	return reg
}
