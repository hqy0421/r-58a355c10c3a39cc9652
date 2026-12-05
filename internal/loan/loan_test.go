package loan

import (
	"context"
	"testing"

	"choircarry/internal/model"
)

func band(low, high int) model.Range { return model.Range{Low: low, High: high} }

// two adjacent songs: song A then song B with a 9-second change window.
func twoSongProgram() model.Program {
	return model.Program{
		Title:   "Pair",
		Singers: []model.Singer{{ID: "home1", Name: "Home One", Home: "S", Range: band(60, 80)}},
		Songs: []model.Song{
			{ID: "first", Title: "First", Chairs: []model.Chair{
				{ID: "c1", Voice: "A", Range: band(55, 66)},
				{ID: "c2", Voice: "B", Range: band(42, 55)},
			}},
			{ID: "second", Title: "Second", GapBefore: 9, Chairs: []model.Chair{
				{ID: "d1", Voice: "A", Range: band(52, 64)},
				{ID: "d2", Voice: "T", Range: band(50, 66)},
			}},
		},
	}
}

func gapsFor(program model.Program) []model.Gap {
	gaps := make([]model.Gap, 0)
	for _, song := range program.Songs {
		for _, chair := range song.Chairs {
			gaps = append(gaps, model.Gap{Seat: model.Seat{SongID: song.ID, ChairID: chair.ID}, Voice: chair.Voice})
		}
	}
	return gaps
}

func TestMinimisesBorrowersByReusingGuestAcrossSongs(t *testing.T) {
	program := twoSongProgram()
	// One guest can sing A in both songs and keeps the same voice (free hold),
	// another covers B and T. Two guests should staff all four chairs.
	roster := Roster{
		Title: "Guests",
		Neighbors: []Neighbor{
			{ID: "alto", Name: "Alto Guest", Home: "A", Range: band(50, 70), SwitchSeconds: 5},
			{ID: "low", Name: "Low Guest", Home: "B", Covers: []string{"T"}, Range: band(40, 67), SwitchSeconds: 8},
		},
	}
	report, err := Plan(context.Background(), program, roster, nil,
		[]string{"first", "second"}, gapsFor(program))
	if err != nil {
		t.Fatal(err)
	}
	if !report.Exact {
		t.Fatal("small input must be solved exactly, not budget-limited")
	}
	if !report.AllFilled || report.BorrowedCount != 2 || report.FilledSeats != 4 {
		t.Fatalf("expected 2 guests to cover 4 chairs, got %+v", report)
	}
	// The alto guest must hold the same A chair in both songs (same song order).
	var alto *Assignment
	for i := range report.Assignments {
		if report.Assignments[i].SingerID == "alto" {
			alto = &report.Assignments[i]
		}
	}
	if alto == nil || len(alto.Seats) != 2 || alto.VoiceMove != nil {
		t.Fatalf("alto should hold A in both songs with no voice move: %+v", alto)
	}
}

func TestSameSongGuestCannotHoldTwoChairs(t *testing.T) {
	program := twoSongProgram()
	// A single guest qualifies for both A chairs in the first song but cannot
	// occupy two chairs at once, so one first-song A... here both first-song
	// chairs differ in voice; give one guest covering A only.
	roster := Roster{
		Title: "Guests",
		Neighbors: []Neighbor{
			{ID: "only-alto", Name: "Only Alto", Home: "A", Range: band(50, 70), SwitchSeconds: 5},
		},
	}
	report, err := Plan(context.Background(), program, roster, nil,
		[]string{"first", "second"}, gapsFor(program))
	if err != nil {
		t.Fatal(err)
	}
	// The guest can fill at most two A chairs (one per song); B and T stay empty.
	if report.FilledSeats != 2 || report.AllFilled || len(report.RemainingGaps) != 2 {
		t.Fatalf("one guest must not double-book a song: %+v", report)
	}
	for _, seat := range report.RemainingGaps {
		if seat.SongID != "first" && seat.SongID != "second" {
			t.Fatalf("unexpected remaining seat %+v", seat)
		}
	}
}

func TestChangeWindowBlocksCrossSongMove(t *testing.T) {
	program := twoSongProgram()
	// One guest can cover every chair on voice/range, but every voice change
	// takes longer than the 9-second window, so no chair may be reused across
	// songs. With one guest, at most one chair per song can be filled.
	slow := Neighbor{
		ID: "slow", Name: "Slow Switch", Home: "A", Covers: []string{"B", "T"},
		Range: band(40, 70), SwitchSeconds: 30,
	}
	roster := Roster{Title: "Guests", Neighbors: []Neighbor{slow}}
	report, err := Plan(context.Background(), program, roster, nil,
		[]string{"first", "second"}, gapsFor(program))
	if err != nil {
		t.Fatal(err)
	}
	if report.BorrowedCount != 1 || report.FilledSeats != 2 {
		t.Fatalf("slow guest should fill one chair per song only: %+v", report)
	}
	for _, assignment := range report.Assignments {
		if assignment.VoiceMove != nil {
			t.Fatalf("no feasible cross-song move should be reported: %+v", assignment)
		}
	}
}

func TestDirectedMoveFitsWindowButGenericSwitchDoesNot(t *testing.T) {
	// First song only needs a B chair, second needs A and T, so the B-home
	// guest can reuse into A via a directed B->A move (7s <= 9s window) even
	// though their generic switch (20s) would not fit, mirroring
	// carry.RequiredTime.
	program := model.Program{
		Title:   "Pair",
		Singers: []model.Singer{{ID: "home1", Name: "Home One", Home: "S", Range: band(60, 80)}},
		Songs: []model.Song{
			{ID: "first", Title: "First", Chairs: []model.Chair{
				{ID: "c2", Voice: "B", Range: band(42, 55)},
			}},
			{ID: "second", Title: "Second", GapBefore: 9, Chairs: []model.Chair{
				{ID: "d1", Voice: "A", Range: band(52, 64)},
				{ID: "d2", Voice: "T", Range: band(50, 66)},
			}},
		},
	}
	guest := Neighbor{
		ID: "dir", Name: "Directed", Home: "B", Covers: []string{"A", "T"},
		Range: band(40, 70), SwitchSeconds: 20,
		Moves: []model.MoveRule{{From: "B", To: "A", Seconds: 7}},
	}
	roster := Roster{Title: "Guests", Neighbors: []Neighbor{guest,
		{ID: "tenor", Name: "Tenor", Home: "T", Range: band(48, 68), SwitchSeconds: 6}}}
	report, err := Plan(context.Background(), program, roster, nil,
		[]string{"first", "second"}, gapsFor(program))
	if err != nil {
		t.Fatal(err)
	}
	if !report.AllFilled || report.BorrowedCount != 2 {
		t.Fatalf("directed move should let one guest span B->A: %+v", report)
	}
	var dir *Assignment
	for i := range report.Assignments {
		if report.Assignments[i].SingerID == "dir" {
			dir = &report.Assignments[i]
		}
	}
	if dir == nil || dir.VoiceMove == nil || dir.VoiceMove.Required != 7 || !dir.covers("first", "c2") {
		t.Fatalf("expected directed B->A reuse: %+v", dir)
	}
}

func TestUnfillableChairIsMarkedWithReason(t *testing.T) {
	program := twoSongProgram()
	// Nobody can sing the low B chair: the only guest is a high soprano.
	roster := Roster{Title: "Guests", Neighbors: []Neighbor{
		{ID: "high", Name: "High", Home: "S", Covers: []string{"A", "T"}, Range: band(50, 80), SwitchSeconds: 5},
	}}
	report, err := Plan(context.Background(), program, roster, nil,
		[]string{"first", "second"}, gapsFor(program))
	if err != nil {
		t.Fatal(err)
	}
	if report.AllFilled {
		t.Fatal("expected an unfillable chair")
	}
	var ground *ChairReport
	for i := range report.Chairs {
		if report.Chairs[i].ChairID == "c2" {
			ground = &report.Chairs[i]
		}
	}
	if ground == nil || ground.Filled || ground.Reason != "no_eligible_neighbour" {
		t.Fatalf("B chair must be flagged with no eligible neighbour: %+v", ground)
	}
}

func TestRejectsNonAdjacentSongSelection(t *testing.T) {
	program := model.Program{
		Title:   "Three",
		Singers: []model.Singer{{ID: "h", Name: "H", Home: "S", Range: band(60, 80)}},
		Songs: []model.Song{
			{ID: "a", Title: "A", Chairs: []model.Chair{{ID: "x", Voice: "S", Range: band(64, 78)}}},
			{ID: "b", Title: "B", GapBefore: 5, Chairs: []model.Chair{{ID: "x", Voice: "S", Range: band(64, 78)}}},
			{ID: "c", Title: "C", GapBefore: 5, Chairs: []model.Chair{{ID: "x", Voice: "S", Range: band(64, 78)}}},
		},
	}
	roster := Roster{Title: "G", Neighbors: []Neighbor{
		{ID: "g", Name: "G", Home: "S", Range: band(60, 80), SwitchSeconds: 4},
	}}
	gaps := []model.Gap{{Seat: model.Seat{SongID: "a", ChairID: "x"}, Voice: "S"},
		{Seat: model.Seat{SongID: "c", ChairID: "x"}, Voice: "S"}}
	if _, err := Plan(context.Background(), program, roster, nil, []string{"a", "c"}, gaps); err == nil {
		t.Fatal("non-adjacent song selection must be rejected")
	}
}

func TestRejectsGuestIDClashingWithHomeSinger(t *testing.T) {
	program := twoSongProgram()
	roster := Roster{Title: "G", Neighbors: []Neighbor{
		{ID: "home1", Name: "Clash", Home: "A", Range: band(50, 70), SwitchSeconds: 4},
	}}
	if _, err := Plan(context.Background(), program, roster, nil,
		[]string{"first", "second"}, gapsFor(program)); err == nil {
		t.Fatal("guest sharing a home singer ID must be rejected")
	}
}

func (a Assignment) covers(song, chair string) bool {
	for _, seat := range a.Seats {
		if seat.SongID == song && seat.ChairID == chair {
			return true
		}
	}
	return false
}
