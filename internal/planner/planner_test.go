package planner

import (
	"context"
	"reflect"
	"testing"

	"choircarry/internal/model"
)

func TestWholeProgramPlansAroundTightChange(t *testing.T) {
	band := model.Range{Low: 55, High: 67}
	program := model.Program{
		Title: "Two-song set",
		Singers: []model.Singer{
			{ID: "a-flex", Name: "Flex", Home: "A", Covers: []string{"T"}, Range: band, SwitchSeconds: 8},
			{ID: "z-alto", Name: "Alto", Home: "A", Range: band},
		},
		Songs: []model.Song{
			{ID: "opening", Title: "Opening", Chairs: []model.Chair{{ID: "inner", Voice: "A", Range: band}}},
			{ID: "response", Title: "Response", GapBefore: 2, Chairs: []model.Chair{{ID: "answer", Voice: "T", Range: band}}},
		},
	}
	plan, err := Solve(context.Background(), program, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Score.Gaps != 0 || plan.Lineups[0].Placements[0].SingerID != "z-alto" ||
		plan.Lineups[1].Placements[0].SingerID != "a-flex" {
		t.Fatalf("unnecessary gap or bad casting: %+v", plan)
	}
	program.Singers[0], program.Singers[1] = program.Singers[1], program.Singers[0]
	reordered, err := Solve(context.Background(), program, Options{})
	if err != nil || !reflect.DeepEqual(reordered, plan) {
		t.Fatalf("roster reorder changed plan: %+v, %v", reordered, err)
	}

	pin := model.Pin{Seat: model.Seat{SongID: "opening", ChairID: "inner"}, SingerID: "a-flex"}
	pinned, err := Solve(context.Background(), program, Options{Pins: []model.Pin{pin}})
	if err != nil {
		t.Fatal(err)
	}
	if len(pinned.Gaps) != 1 || pinned.Gaps[0].SongID != "response" ||
		pinned.Gaps[0].Reason != "adjacent_transition_conflict" || pinned.Gaps[0].Eligible != 1 {
		t.Fatalf("expected an explained gap after the pin, got %+v", pinned)
	}

	second := model.Pin{Seat: model.Seat{SongID: "response", ChairID: "answer"}, SingerID: "a-flex"}
	if _, err := Solve(context.Background(), program, Options{Pins: []model.Pin{pin, second}}); err == nil {
		t.Fatal("accepted an impossible pinned move")
	}
}

func TestSeparateChairsCannotShareSinger(t *testing.T) {
	band := model.Range{Low: 48, High: 67}
	p := model.Program{
		Title:   "Two inner lines",
		Singers: []model.Singer{{ID: "inner", Name: "Inner", Home: "A", Range: band}},
		Songs: []model.Song{{ID: "duet", Title: "Duet", Chairs: []model.Chair{
			{ID: "a1", Voice: "A", Range: band},
			{ID: "a2", Voice: "A", Range: band},
		}}},
	}
	result, err := Solve(context.Background(), p, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Score.Gaps != 1 || len(result.Gaps) != 1 ||
		result.Gaps[0].Reason != "all_eligible_singers_assigned" {
		t.Fatalf("duplicate use of a singer or missing gap: %+v", result)
	}
}
