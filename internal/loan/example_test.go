package loan

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"choircarry/internal/model"
)

func loadExampleProgram(t *testing.T) model.Program {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "examples", "evening.json"))
	if err != nil {
		t.Fatal(err)
	}
	var program model.Program
	if err := json.Unmarshal(raw, &program); err != nil {
		t.Fatal(err)
	}
	return program
}

func TestExampleRosterPlansTheAdjacentPair(t *testing.T) {
	program := loadExampleProgram(t)
	roster, err := ReadRoster(filepath.Join("..", "..", "examples", "northside-neighbors.json"))
	if err != nil {
		t.Fatal(err)
	}

	// After ren, kai and lina withdraw, lantern (inner A, ground B) and river
	// (inner A, answer T) each carry two empty chairs.
	gaps := []model.Gap{
		{Seat: model.Seat{SongID: "lantern", ChairID: "inner"}, Voice: "A"},
		{Seat: model.Seat{SongID: "lantern", ChairID: "ground"}, Voice: "B"},
		{Seat: model.Seat{SongID: "river", ChairID: "inner"}, Voice: "A"},
		{Seat: model.Seat{SongID: "river", ChairID: "answer"}, Voice: "T"},
	}
	report, err := Plan(context.Background(), program, *roster,
		[]string{"ren", "kai", "lina"}, []string{"lantern", "river"}, gaps)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Exact || !report.AllFilled || report.EmptySeats != 4 ||
		report.FilledSeats != 4 || report.BorrowedCount != 3 {
		t.Fatalf("unexpected loan plan: %+v", report)
	}

	assigned := make(map[model.Seat]string)
	for _, chair := range report.Chairs {
		assigned[model.Seat{SongID: chair.SongID, ChairID: chair.ChairID}] = chair.AssignedTo
	}
	want := map[model.Seat]string{
		{SongID: "lantern", ChairID: "ground"}: "owen",
		{SongID: "river", ChairID: "inner"}:    "owen", // owen reuses B->A in 7s
		{SongID: "river", ChairID: "answer"}:   "quinn",
		{SongID: "lantern", ChairID: "inner"}:  "nora",
	}
	for seat, singer := range want {
		if assigned[seat] != singer {
			t.Fatalf("seat %+v assigned %q, want %q", seat, assigned[seat], singer)
		}
	}

	// Owen's cross-song move must be checked against the real 9-second window.
	var owen *Assignment
	for i := range report.Assignments {
		if report.Assignments[i].SingerID == "owen" {
			owen = &report.Assignments[i]
		}
	}
	if owen == nil || owen.VoiceMove == nil || owen.VoiceMove.Required != 7 ||
		owen.VoiceMove.Window != 9 {
		t.Fatalf("owen should carry a validated B->A move: %+v", owen)
	}
}

func TestReadRosterRejectsMalformedAndClashingIDs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "neighbors.json")

	if err := os.WriteFile(path, []byte(`{"title":"x","neighbors":[`+
		`{"id":"g1","name":"G","home":"S","range":{"low":60,"high":80},"switch_seconds":4}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	roster, err := ReadRoster(path)
	if err != nil {
		t.Fatalf("valid roster rejected: %v", err)
	}
	program := loadExampleProgram(t)
	if err := roster.Validate(program); err != nil {
		t.Fatalf("fresh IDs should validate: %v", err)
	}

	// A guest reusing a home singer ID must fail cross-file validation.
	clash := Roster{Title: "clash", Neighbors: []Neighbor{
		{ID: "lina", Name: "Lina Lookalike", Home: "A", Range: band(50, 70), SwitchSeconds: 4},
	}}
	if err := clash.Validate(program); err == nil {
		t.Fatal("expected a clash with home singer lina to be rejected")
	}

	// Self-validation catches an out-of-range MIDI ceiling.
	bad := Roster{Title: "bad", Neighbors: []Neighbor{
		{ID: "g2", Name: "Bad", Home: "A", Range: band(50, 200), SwitchSeconds: 4},
	}}
	if err := bad.validateSelf(); err == nil {
		t.Fatal("expected an invalid singer range to be rejected")
	}
}
