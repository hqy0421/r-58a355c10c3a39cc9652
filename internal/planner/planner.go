package planner

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"choircarry/internal/carry"
	"choircarry/internal/eligibility"
	"choircarry/internal/model"
)

var ErrBudget = errors.New("program exceeds the exact planning search budget")

const searchBudget = 500_000

type Options struct {
	Pins     []model.Pin
	Excluded []string
	Previous *model.Plan
}

type state struct {
	lineup model.Lineup
	voices map[string]model.Placement
	score  model.Score
	prior  *state
}

type search struct {
	ctx       context.Context
	remaining int
}

func (s *search) step() error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if s.remaining == 0 {
		return ErrBudget
	}
	s.remaining--
	return nil
}

func Solve(ctx context.Context, p model.Program, options Options) (model.Plan, error) {
	if err := p.Validate(); err != nil {
		return model.Plan{}, err
	}
	excluded := make(map[string]bool)
	for _, id := range options.Excluded {
		if _, found := p.Singer(id); !found {
			return model.Plan{}, fmt.Errorf("unknown excluded singer %q", id)
		}
		excluded[id] = true
	}
	singers := make([]model.Singer, 0, len(p.Singers))
	byID := make(map[string]model.Singer)
	for _, singer := range p.Singers {
		if !excluded[singer.ID] {
			singers = append(singers, singer)
			byID[singer.ID] = singer
		}
	}
	slices.SortFunc(singers, func(a, b model.Singer) int { return strings.Compare(a.ID, b.ID) })

	pins, err := pinsBySeat(p, options.Pins, byID)
	if err != nil {
		return model.Plan{}, err
	}
	previous := make(map[model.Seat]string)
	if options.Previous != nil {
		for _, lineup := range options.Previous.Lineups {
			for _, place := range lineup.Placements {
				previous[model.Seat{SongID: lineup.SongID, ChairID: place.ChairID}] = place.SingerID
			}
		}
	}

	s := &search{ctx: ctx, remaining: searchBudget}
	states := []*state{{}}
	for _, song := range p.Songs {
		lineups, err := s.arrangements(song, singers, pins, previous)
		if err != nil {
			return model.Plan{}, err
		}
		next := make([]*state, 0, len(lineups))
		for _, lineup := range lineups {
			var best *state
			for _, prev := range states {
				if err := s.step(); err != nil {
					return model.Plan{}, err
				}
				switches, possible := carry.Changes(byID, prev.voices, lineup.voices, song.GapBefore)
				if !possible {
					continue
				}
				combined := add(prev.score, lineup.score)
				combined.VoiceSwitches += switches
				if best == nil {
					best = &state{lineup: lineup.lineup, voices: lineup.voices, score: combined, prior: prev}
				} else if better(combined, best.score) {
					best.score, best.prior = combined, prev
				}
			}
			if best != nil {
				next = append(next, best)
			}
		}
		if len(next) == 0 {
			return model.Plan{}, fmt.Errorf("manual pins cannot be satisfied by song %q", song.ID)
		}
		states = next
	}

	best := states[0]
	for _, candidate := range states[1:] {
		if better(candidate.score, best.score) {
			best = candidate
		}
	}
	plan := model.Plan{Lineups: make([]model.Lineup, len(p.Songs)), Score: best.score}
	for i := len(plan.Lineups) - 1; i >= 0; i-- {
		plan.Lineups[i] = best.lineup
		best = best.prior
	}
	plan.Transitions = carry.Transitions(p, plan)
	plan.Gaps = describeGaps(p, plan, singers, byID)
	return plan, nil
}

func pinsBySeat(p model.Program, input []model.Pin, singers map[string]model.Singer) (map[model.Seat]string, error) {
	pins := make(map[model.Seat]string)
	used := make(map[[2]string]bool)
	for _, pin := range input {
		if !p.HasSeat(pin.Seat) {
			return nil, fmt.Errorf("unknown pinned chair %q in song %q", pin.ChairID, pin.SongID)
		}
		if _, ok := singers[pin.SingerID]; !ok {
			return nil, fmt.Errorf("unavailable pinned singer %q", pin.SingerID)
		}
		key := [2]string{pin.SongID, pin.SingerID}
		if _, ok := pins[pin.Seat]; ok || used[key] {
			return nil, fmt.Errorf("pins repeat seat or singer in song %q", pin.SongID)
		}
		pins[pin.Seat] = pin.SingerID
		used[key] = true
	}
	return pins, nil
}

func (s *search) arrangements(song model.Song, singers []model.Singer, pins, previous map[model.Seat]string) ([]state, error) {
	choices := make([][]model.Singer, len(song.Chairs))
	reserved := make(map[string]bool)
	for _, chair := range song.Chairs {
		if id := pins[model.Seat{SongID: song.ID, ChairID: chair.ID}]; id != "" {
			reserved[id] = true
		}
	}
	for i, chair := range song.Chairs {
		pin := pins[model.Seat{SongID: song.ID, ChairID: chair.ID}]
		for _, singer := range eligibility.ForChair(singers, chair) {
			if singer.ID == pin || (pin == "" && !reserved[singer.ID]) {
				choices[i] = append(choices[i], singer)
			}
		}
		if pin == "" {
			choices[i] = append(choices[i], model.Singer{})
		} else if len(choices[i]) == 0 {
			return nil, fmt.Errorf("pinned singer %q is ineligible for chair %q in song %q", pin, chair.ID, song.ID)
		}
	}

	arrangements := make([]state, 0)
	path := make([]model.Placement, len(song.Chairs))
	used := make(map[string]bool)
	var walk func(int, model.Score) error
	walk = func(i int, score model.Score) error {
		if err := s.step(); err != nil {
			return err
		}
		if i == len(song.Chairs) {
			lineup := model.Lineup{SongID: song.ID, Placements: slices.Clone(path)}
			arrangements = append(arrangements, state{lineup: lineup, voices: lineup.BySinger(), score: score})
			return nil
		}
		chair := song.Chairs[i]
		for _, singer := range choices[i] {
			if singer.ID != "" && used[singer.ID] {
				continue
			}
			path[i] = model.Placement{ChairID: chair.ID, Voice: chair.Voice, SingerID: singer.ID}
			used[singer.ID] = true
			cost := score
			if singer.ID == "" {
				cost.Gaps++
			} else if singer.Home != chair.Voice {
				cost.Covers++
			}
			key := model.Seat{SongID: song.ID, ChairID: chair.ID}
			if before, known := previous[key]; known && before != singer.ID {
				cost.ChangedSeats++
			}
			if err := walk(i+1, cost); err != nil {
				return err
			}
			delete(used, singer.ID)
		}
		return nil
	}
	err := walk(0, model.Score{})
	return arrangements, err
}

func add(a, b model.Score) model.Score {
	return model.Score{
		Gaps: a.Gaps + b.Gaps, ChangedSeats: a.ChangedSeats + b.ChangedSeats,
		VoiceSwitches: a.VoiceSwitches + b.VoiceSwitches, Covers: a.Covers + b.Covers,
	}
}

func better(a, b model.Score) bool {
	av := [4]int{a.Gaps, a.ChangedSeats, a.VoiceSwitches, a.Covers}
	bv := [4]int{b.Gaps, b.ChangedSeats, b.VoiceSwitches, b.Covers}
	for i, value := range av {
		if value != bv[i] {
			return value < bv[i]
		}
	}
	return false
}
