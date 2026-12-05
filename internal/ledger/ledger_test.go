package ledger

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"choircarry/internal/model"
	"choircarry/internal/recovery"
)

func TestFailedSaveAndStaleAppendDoNotAdvance(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "concert.json")
	l, err := Open(path, "program")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Issue(nil, model.Plan{}); err == nil {
		t.Fatal("issue succeeded with its file path blocked by a directory")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	entry, err := l.Issue(nil, model.Plan{})
	if err != nil || entry.ID != "plan-0001" {
		t.Fatalf("failed attempt advanced the ID: %+v, %v", entry, err)
	}
	_, err = l.Append(entry.ID, 0, recovery.Report{SingerID: "vera"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append(entry.ID, 0, recovery.Report{SingerID: "kai"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale revision did not conflict: %v", err)
	}
	fresh, err := Open(path, "program")
	if err != nil {
		t.Fatal(err)
	}
	entry, err = fresh.Get(entry.ID)
	if err != nil || len(entry.Withdrawals) != 1 || entry.Withdrawals[0].SingerID != "vera" {
		t.Fatalf("persisted revision mismatch: %+v, %v", entry, err)
	}
	if _, err := Open(path, "different program"); err == nil {
		t.Fatal("opened ledger for a different program")
	}
}
