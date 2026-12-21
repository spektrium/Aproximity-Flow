package secretprovider

import "fmt"

// Registry holds compiled-in adapters. It is not a plugin loader.
type Registry struct {
	adapters map[string]Adapter
}

// NewRegistry returns the adapters shipped with this build.
func NewRegistry() *Registry {
	r := &Registry{adapters: map[string]Adapter{}}
	r.Register(Infisical{})
	return r
}

// Register adds a typed adapter. Duplicate types replace the previous adapter.
func (r *Registry) Register(adapter Adapter) {
	if r.adapters == nil {
		r.adapters = map[string]Adapter{}
	}
	r.adapters[adapter.Type()] = adapter
}

// Adapter returns a registered adapter.
func (r *Registry) Adapter(kind string) (Adapter, error) {
	adapter, ok := r.adapters[kind]
	if !ok {
		return nil, fail(CategoryUnsupported, false)
	}
	return adapter, nil
}

// Types lists supported provider types. Unsupported products are omitted.
func (r *Registry) Types() []map[string]any {
	out := make([]map[string]any, 0, len(r.adapters))
	for _, adapter := range r.adapters {
		out = append(out, map[string]any{
			"type":         adapter.Type(),
			"capabilities": adapter.Capabilities(),
		})
	}
	return out
}

func (r *Registry) String() string {
	return fmt.Sprintf("registry{%d}", len(r.adapters))
}
