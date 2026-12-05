package brief

import (
	"fmt"
	"strings"

	"choircarry/internal/carry"
	"choircarry/internal/model"
)

type SeatNote struct {
	ChairID  string      `json:"chair_id"`
	Voice    string      `json:"voice"`
	SingerID string      `json:"singer_id"`
	Name     string      `json:"name"`
	Range    model.Range `json:"range"`
	Gap      string      `json:"gap_reason,omitempty"`
}

type RunRow struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Number      int               `json:"number"`
	Start       string            `json:"starts_at,omitempty"`
	End         string            `json:"ends_at,omitempty"`
	Cue         string            `json:"cue,omitempty"`
	Accompanist string            `json:"accompanist,omitempty"`
	GapBefore   int               `json:"gap_before_seconds"`
	Seats       []SeatNote        `json:"seats"`
	Actions     []carry.ActionRow `json:"calls"`
}

type Runbook struct {
	Program  string      `json:"program"`
	PlanID   string      `json:"plan_id"`
	Revision int         `json:"revision"`
	Venue    string      `json:"venue,omitempty"`
	Day      string      `json:"day,omitempty"`
	Lead     string      `json:"stage_lead,omitempty"`
	EndsAt   string      `json:"ends_at,omitempty"`
	Score    model.Score `json:"score"`
	Songs    []RunRow    `json:"songs"`
}

func Build(p model.Program, plan model.Plan, id string, revision int, setup *Setup) (Runbook, error) {
	work := Runbook{Program: p.Title, PlanID: id, Revision: revision, Score: plan.Score,
		Songs: make([]RunRow, 0, len(p.Songs))}
	wait := make(map[model.Seat]string, len(plan.Gaps))
	for _, gap := range plan.Gaps {
		wait[gap.Seat] = gap.Reason
	}
	if len(plan.Lineups) != len(p.Songs) {
		return Runbook{}, fmt.Errorf("plan does not cover the program")
	}
	for i, song := range p.Songs {
		if song.ID != plan.Lineups[i].SongID || len(song.Chairs) != len(plan.Lineups[i].Placements) {
			return Runbook{}, fmt.Errorf("issued song %q does not match the program", song.ID)
		}
	}
	actions := carry.BySong(p, plan)
	current := 0
	tracks := make(map[string]Track, len(p.Songs))
	if setup != nil {
		if err := setup.Validate(p); err != nil {
			return Runbook{}, err
		}
		work.Venue, work.Day, work.Lead = setup.Venue, setup.EventDay, setup.StageLead
		current = startSeconds(setup.Start)
		for _, track := range setup.Tracks {
			tracks[track.SongID] = track
		}
	}
	for index, song := range p.Songs {
		row := RunRow{ID: song.ID, Title: song.Title, Number: index + 1, GapBefore: song.GapBefore,
			Seats: make([]SeatNote, 0, len(song.Chairs)), Actions: actions[index].Rows}
		if track, timed := tracks[song.ID]; timed {
			current += song.GapBefore
			row.Start = clockText(current)
			current += track.Duration
			row.End = clockText(current)
			row.Cue, row.Accompanist = track.Cue, track.Accompanist
			work.EndsAt = row.End
		}
		line := plan.Lineups[index]
		for _, chair := range song.Chairs {
			seat := model.Seat{SongID: song.ID, ChairID: chair.ID}
			place, exists := line.Placement(chair.ID)
			if !exists || place.Voice != chair.Voice {
				return Runbook{}, fmt.Errorf("plan is missing a valid placement for %q/%q", song.ID, chair.ID)
			}
			if place.SingerID != "" {
				if _, known := p.Singer(place.SingerID); !known {
					return Runbook{}, fmt.Errorf("plan includes unknown singer %q", place.SingerID)
				}
			}
			row.Seats = append(row.Seats, SeatNote{ChairID: chair.ID, Voice: chair.Voice, SingerID: place.SingerID,
				Name: p.SingerLabel(place.SingerID), Range: chair.Range, Gap: wait[seat]})
		}
		work.Songs = append(work.Songs, row)
	}
	return work, nil
}

func (r Runbook) Song(id string) (RunRow, bool) {
	for _, item := range r.Songs {
		if item.ID == id {
			return item, true
		}
	}
	return RunRow{}, false
}

func (r Runbook) Caption() string {
	parts := []string{r.Program}
	for _, item := range []string{r.Venue, r.Day} {
		if item != "" {
			parts = append(parts, item)
		}
	}
	return strings.Join(parts, " · ")
}
