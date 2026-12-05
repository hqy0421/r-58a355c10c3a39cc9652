package recovery

import (
	"context"
	"fmt"
	"slices"

	"choircarry/internal/model"
	"choircarry/internal/planner"
)

type Change struct {
	model.Seat
	Voice string `json:"voice"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type Report struct {
	SingerID string      `json:"singer_id"`
	Excluded []string    `json:"excluded"`
	Plan     model.Plan  `json:"plan"`
	Changes  []Change    `json:"changes"`
	NewGaps  []model.Gap `json:"new_gaps"`
}

func Withdraw(ctx context.Context, p model.Program, current model.Plan, pins []model.Pin, absent []string, departing string) (Report, error) {
	if _, exists := p.Singer(departing); !exists {
		return Report{}, fmt.Errorf("unknown singer %q", departing)
	}
	if slices.Contains(absent, departing) {
		return Report{}, fmt.Errorf("singer %q has already withdrawn", departing)
	}
	excluded := append(slices.Clone(absent), departing)
	retained := make([]model.Pin, 0, len(pins))
	for _, pin := range pins {
		if !slices.Contains(excluded, pin.SingerID) {
			retained = append(retained, pin)
		}
	}
	plan, err := planner.Solve(ctx, p, planner.Options{Pins: retained, Excluded: excluded, Previous: &current})
	if err != nil {
		return Report{}, err
	}
	return compare(current, plan, departing, excluded), nil
}

func compare(before, after model.Plan, departing string, excluded []string) Report {
	report := Report{
		SingerID: departing, Excluded: excluded, Plan: after,
		Changes: make([]Change, 0), NewGaps: make([]model.Gap, 0),
	}
	previous := make(map[model.Seat]string)
	for _, lineup := range before.Lineups {
		for _, place := range lineup.Placements {
			previous[model.Seat{SongID: lineup.SongID, ChairID: place.ChairID}] = place.SingerID
		}
	}
	for _, lineup := range after.Lineups {
		for _, place := range lineup.Placements {
			seat := model.Seat{SongID: lineup.SongID, ChairID: place.ChairID}
			old := previous[seat]
			if old != place.SingerID {
				report.Changes = append(report.Changes, Change{Seat: seat, Voice: place.Voice, From: old, To: place.SingerID})
			}
		}
	}
	for _, gap := range after.Gaps {
		if previous[gap.Seat] != "" {
			report.NewGaps = append(report.NewGaps, gap)
		}
	}
	return report
}
