package stats

import "testing"

func TestCounterSnap(t *testing.T) {
	var c Counter

	if got := c.Snap(); got != (Snapshot{}) {
		t.Fatalf("expected zero snapshot, got %+v", got)
	}

	c.Total.Add(3)
	c.Success.Add(2)
	c.Fallback.Add(1)
	c.Errors.Add(4)

	want := Snapshot{Total: 3, Success: 2, Fallback: 1, Errors: 4}
	if got := c.Snap(); got != want {
		t.Fatalf("snapshot mismatch: got %+v want %+v", got, want)
	}
}
