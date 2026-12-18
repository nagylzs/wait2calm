package gap

import (
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T, path string) *Gap {
	t.Helper()
	g, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	return g
}

func TestLockIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	first, second := open(t, path), open(t, path)
	if ok, err := first.TryLock(); !ok || err != nil {
		t.Fatalf("first: ok=%v err=%v", ok, err)
	}
	if ok, err := second.TryLock(); ok || err != nil {
		t.Fatalf("second while the first holds it: ok=%v err=%v", ok, err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if ok, err := second.TryLock(); !ok || err != nil {
		t.Fatalf("second after the first closed: ok=%v err=%v", ok, err)
	}
}

func TestRemaining(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	g := open(t, path)
	now := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
	if got := g.Remaining(now, 15*time.Second); got != 0 {
		t.Errorf("new file: %v", got)
	}
	if err := g.Mark(now.Add(-5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// another handle reads what the first one wrote
	other := open(t, path)
	if got := other.Remaining(now, 15*time.Second); got != 10*time.Second {
		t.Errorf("5s after the mark: %v", got)
	}
	if got := other.Remaining(now.Add(20*time.Second), 15*time.Second); got != 0 {
		t.Errorf("25s after the mark: %v", got)
	}
	// a mark in the future does not make anybody wait
	if err := g.Mark(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := other.Remaining(now, 15*time.Second); got != 0 {
		t.Errorf("mark in the future: %v", got)
	}
	// a shorter mark after a longer one leaves no garbage behind
	if err := g.Mark(time.Date(2026, 12, 18, 12, 59, 50, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if got := other.Remaining(now, 15*time.Second); got != 5*time.Second {
		t.Errorf("after rewriting: %v", got)
	}
}
