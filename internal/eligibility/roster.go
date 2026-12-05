package eligibility

import (
	"fmt"
	"slices"
	"strings"

	"choircarry/internal/model"
)

type Candidate struct {
	SingerID string      `json:"singer_id"`
	Name     string      `json:"name"`
	Home     string      `json:"home"`
	Range    model.Range `json:"range"`
	Fit      string      `json:"fit"`
	LowMiss  int         `json:"low_miss"`
	HighMiss int         `json:"high_miss"`
	Blocked  bool        `json:"blocked_by_withdrawal"`
	Assigned string      `json:"assigned_chair,omitempty"`
}

type Roster struct {
	Seat        model.Seat  `json:"seat"`
	Title       string      `json:"title"`
	Voice       string      `json:"voice"`
	Required    model.Range `json:"required"`
	Assigned    string      `json:"assigned,omitempty"`
	HomeCount   int         `json:"home_count"`
	CoverCount  int         `json:"cover_count"`
	Unavailable int         `json:"unavailable_count"`
	Candidates  []Candidate `json:"candidates"`
}

func Assess(p model.Program, seat model.Seat, plan *model.Plan, excluded []string) (Roster, error) {
	song, exists := p.Song(seat.SongID)
	if !exists {
		return Roster{}, fmt.Errorf("song %q not found", seat.SongID)
	}
	chair, exists := song.Chair(seat.ChairID)
	if !exists {
		return Roster{}, fmt.Errorf("chair %q not found in %q", seat.ChairID, seat.SongID)
	}
	result := Roster{Seat: seat, Title: song.Title, Voice: chair.Voice, Required: chair.Range,
		Candidates: make([]Candidate, 0, len(p.Singers))}
	var held map[string]model.Placement
	if plan != nil {
		lineup, ok := plan.Lineup(song.ID)
		if !ok {
			return Roster{}, fmt.Errorf("issued plan is missing %q", song.ID)
		}
		place, ok := lineup.Placement(chair.ID)
		if !ok {
			return Roster{}, fmt.Errorf("issued plan is missing chair %q", chair.ID)
		}
		result.Assigned = place.SingerID
		held = lineup.BySinger()
	}
	for _, singer := range p.Singers {
		fit := Classify(singer, chair)
		candidate := Candidate{
			SingerID: singer.ID, Name: singer.Name, Home: singer.Home, Range: singer.Range, Fit: fit,
			LowMiss: max(0, singer.Range.Low-chair.Range.Low), HighMiss: max(0, chair.Range.High-singer.Range.High),
			Blocked: slices.Contains(excluded, singer.ID), Assigned: held[singer.ID].ChairID,
		}
		switch {
		case candidate.Blocked:
			result.Unavailable++
		case fit == Home:
			result.HomeCount++
		case fit == Cover:
			result.CoverCount++
		}
		result.Candidates = append(result.Candidates, candidate)
	}
	slices.SortStableFunc(result.Candidates, func(a, b Candidate) int {
		if a.Blocked != b.Blocked {
			if a.Blocked {
				return 1
			}
			return -1
		}
		if order := fitRank(a.Fit) - fitRank(b.Fit); order != 0 {
			return order
		}
		return strings.Compare(a.SingerID, b.SingerID)
	})
	return result, nil
}

func fitRank(label string) int {
	switch label {
	case Home:
		return 0
	case Cover:
		return 1
	case OutOfRange:
		return 2
	default:
		return 3
	}
}
