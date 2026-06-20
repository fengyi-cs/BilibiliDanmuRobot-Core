// Package stats provides lightweight atomic counters for AI call outcomes.
package stats

import "sync/atomic"

// Counter holds atomic counters for AI call outcomes.
type Counter struct {
	Total    atomic.Int64
	Success  atomic.Int64
	Fallback atomic.Int64 // times FallbackText was returned
	Errors   atomic.Int64 // provider errors before fallback
}

// Snapshot returns a point-in-time copy as plain ints.
type Snapshot struct {
	Total    int64
	Success  int64
	Fallback int64
	Errors   int64
}

// Snap returns a consistent-ish snapshot of the current counter values.
func (c *Counter) Snap() Snapshot {
	return Snapshot{
		Total:    c.Total.Load(),
		Success:  c.Success.Load(),
		Fallback: c.Fallback.Load(),
		Errors:   c.Errors.Load(),
	}
}
