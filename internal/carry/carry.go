package carry

import "choircarry/internal/model"

func RequiredTime(singer model.Singer, from, to string) int {
	if from == to {
		return 0
	}
	for _, rule := range singer.Moves {
		if rule.From == from && rule.To == to {
			return rule.Seconds
		}
	}
	return singer.SwitchSeconds
}

func Changes(singers map[string]model.Singer, from, to map[string]model.Placement, gap int) (count int, feasible bool) {
	for id, arriving := range to {
		departing, stays := from[id]
		if !stays || departing.Voice == arriving.Voice {
			continue
		}
		if RequiredTime(singers[id], departing.Voice, arriving.Voice) > gap {
			return 0, false
		}
		count++
	}
	return count, true
}

func Transitions(p model.Program, plan model.Plan) []model.Transition {
	result := make([]model.Transition, 0)
	for i := 1; i < len(plan.Lineups); i++ {
		previous := plan.Lineups[i-1]
		current := plan.Lineups[i]
		from := previous.BySinger()
		for _, arriving := range current.Placements {
			departing, stays := from[arriving.SingerID]
			if !stays || departing.Voice == arriving.Voice {
				continue
			}
			singer, _ := p.Singer(arriving.SingerID)
			result = append(result, model.Transition{
				SingerID: singer.ID, FromSong: previous.SongID, ToSong: current.SongID,
				FromVoice: departing.Voice, ToVoice: arriving.Voice,
				Required: RequiredTime(singer, departing.Voice, arriving.Voice), Available: p.Songs[i].GapBefore,
			})
		}
	}
	return result
}

type Call struct {
	SongID   string `json:"song_id"`
	Title    string `json:"title"`
	Action   string `json:"action"`
	Voice    string `json:"voice,omitempty"`
	ChairID  string `json:"chair_id,omitempty"`
	Required int    `json:"required_seconds,omitempty"`
	Window   int    `json:"window_seconds"`
}

func Calls(p model.Program, plan model.Plan, singer model.Singer) []Call {
	calls := make([]Call, 0)
	var previous model.Placement
	for i, lineup := range plan.Lineups {
		current, singing := lineup.BySinger()[singer.ID]
		call := Call{SongID: lineup.SongID, Title: p.Songs[i].Title, Window: p.Songs[i].GapBefore}
		switch {
		case singing && previous.SingerID == "":
			call.Action = "enter"
		case singing && current.Voice != previous.Voice:
			call.Action = "switch"
			call.Required = RequiredTime(singer, previous.Voice, current.Voice)
		case singing:
			call.Action = "hold"
		case previous.SingerID != "":
			call.Action = "exit"
		default:
			call.Action = "off"
		}
		call.Voice = current.Voice
		call.ChairID = current.ChairID
		calls = append(calls, call)
		previous = current
	}
	return calls
}
