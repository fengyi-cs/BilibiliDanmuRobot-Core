package provider

import "fmt"

var registry = map[string]Factory{}

// Register associates a name with a factory. Call from init() in each provider file.
func Register(name string, f Factory) {
	registry[name] = f
}

// Get returns a Provider built from the named factory and config.
// Returns error if name is unknown.
func Get(name string, cfg Config) (Provider, error) {
	f, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("provider %q not registered", name)
	}
	return f(cfg)
}
