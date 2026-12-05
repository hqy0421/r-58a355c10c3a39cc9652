package planner

import (
	"choircarry/internal/carry"
	"choircarry/internal/eligibility"
	"choircarry/internal/model"
)

func describeGaps(p model.Program, plan model.Plan, singers []model.Singer, byID map[string]model.Singer) []model.Gap {
	gaps := make([]model.Gap, 0)
	voices := make([]map[string]model.Placement, len(plan.Lineups))
	for i, lineup := range plan.Lineups {
		voices[i] = lineup.BySinger()
	}
	for i, song := range p.Songs {
		for j, chair := range song.Chairs {
			place := plan.Lineups[i].Placements[j]
			if place.SingerID != "" {
				continue
			}
			candidates := eligibility.ForChair(singers, chair)
			reason := "no_eligible_singer"
			if len(candidates) > 0 {
				reason = "all_eligible_singers_assigned"
			}
			for _, singer := range candidates {
				if _, assigned := voices[i][singer.ID]; assigned {
					continue
				}
				reason = "adjacent_transition_conflict"
				hypothetical := map[string]model.Placement{singer.ID: place}
				if i > 0 {
					if _, possible := carry.Changes(byID, voices[i-1], hypothetical, song.GapBefore); !possible {
						continue
					}
				}
				if i+1 < len(p.Songs) {
					if _, possible := carry.Changes(byID, hypothetical, voices[i+1], p.Songs[i+1].GapBefore); !possible {
						continue
					}
				}
				reason = "unfilled"
				break
			}
			gaps = append(gaps, model.Gap{
				Seat: model.Seat{SongID: song.ID, ChairID: chair.ID}, Voice: chair.Voice,
				Reason: reason, Eligible: len(candidates),
			})
		}
	}
	return gaps
}
