package loan

import (
	"slices"
	"strings"

	"choircarry/internal/model"
)

func (s *solver) buildReport(roster Roster, withdrawn []string, chosen []int, choices []choice) Report {
	assignmentByChair := make(map[int]int)
	for _, c := range choices {
		if c.neighbor >= 0 {
			assignmentByChair[c.chair] = c.neighbor
		}
	}

	report := Report{
		ProgramTitle:   s.program.Title,
		NeighbourTitle: roster.Title,
		Withdrawn:      slices.Clone(withdrawn),
		RemainingGaps:  make([]model.Seat, 0),
		Chairs:         make([]ChairReport, 0, len(s.chairs)),
		Assignments:    make([]Assignment, 0),
	}
	for _, index := range chosen {
		report.SongIDs = append(report.SongIDs, s.program.Songs[index].ID)
	}
	report.EmptySeats = len(s.chairs)

	// Per-chair candidate detail.
	for i, ec := range s.chairs {
		item := ChairReport{
			SongID: ec.song.ID, SongTitle: ec.song.Title, ChairID: ec.chair.ID,
			Voice: ec.chair.Voice, Required: ec.chair.Range, GapWindow: ec.song.GapBefore,
			Candidates: make([]CandidateFit, 0, len(s.neighbors)),
		}
		for n := range s.neighbors {
			neighbor := s.neighbors[n]
			fit := neighbor.fit(ec.chair)
			switch fit {
			case "home":
				item.HomeCount++
			case "cover":
				item.CoverCount++
			case "out_of_range":
				item.OutOfRange++
			default:
				item.Unapproved++
			}
			candidate := CandidateFit{
				SingerID: neighbor.ID, Name: neighbor.Name, Choir: neighbor.Choir, Home: neighbor.Home,
				Fit:      fit,
				LowMiss:  max(0, neighbor.Range.Low-ec.chair.Range.Low),
				HighMiss: max(0, ec.chair.Range.High-neighbor.Range.High),
			}
			// Cross-song timing is only meaningful when the guest already holds
			// a chair in the immediately preceding song. A missed song breaks
			// adjacency, so no change window applies.
			if prior, used := s.immediatePrior(choices, n, ec.songIndex); used {
				need := neighbor.moveTime(prior.voice, ec.chair.Voice)
				candidate.MoveRequired = need
				candidate.MoveWindow = ec.song.GapBefore
				candidate.TimingOK = need <= ec.song.GapBefore
			}
			item.Candidates = append(item.Candidates, candidate)
		}
		slices.SortStableFunc(item.Candidates, func(a, b CandidateFit) int {
			if rank := fitRank(a.Fit) - fitRank(b.Fit); rank != 0 {
				return rank
			}
			return strings.Compare(a.SingerID, b.SingerID)
		})
		if n, ok := assignmentByChair[i]; ok {
			item.Filled = true
			item.AssignedTo = s.neighbors[n].ID
			item.AssignedFit = s.neighbors[n].fit(ec.chair)
			report.FilledSeats++
		} else {
			item.Reason = s.unfilledReason(ec)
			report.RemainingGaps = append(report.RemainingGaps,
				model.Seat{SongID: ec.song.ID, ChairID: ec.chair.ID})
		}
		report.Chairs = append(report.Chairs, item)
	}

	// Per-singer route, ordered by neighbour ID.
	used := make(map[int][]int)
	for i, c := range choices {
		if c.neighbor >= 0 {
			used[c.neighbor] = append(used[c.neighbor], i)
		}
	}
	neighborIDs := make([]int, 0, len(used))
	for n := range used {
		neighborIDs = append(neighborIDs, n)
	}
	slices.SortFunc(neighborIDs, func(a, b int) int { return strings.Compare(s.neighbors[a].ID, s.neighbors[b].ID) })
	for _, n := range neighborIDs {
		neighbor := s.neighbors[n]
		assignment := Assignment{
			SingerID: neighbor.ID, Name: neighbor.Name, Choir: neighbor.Choir, Home: neighbor.Home,
			Seats: make([]SeatSlot, 0, len(used[n])),
		}
		var previousVoice string
		var previousSongIndex = -1
		for _, chairIndex := range used[n] {
			ec := s.chairs[chairIndex]
			fit := neighbor.fit(ec.chair)
			assignment.Seats = append(assignment.Seats, SeatSlot{
				SongID: ec.song.ID, SongTitle: ec.song.Title, ChairID: ec.chair.ID,
				Voice: ec.chair.Voice, Fit: fit,
			})
			if previousSongIndex >= 0 && ec.songIndex == previousSongIndex+1 && previousVoice != ec.chair.Voice {
				need := neighbor.moveTime(previousVoice, ec.chair.Voice)
				assignment.VoiceMove = &MoveNote{
					FromSong: s.program.Songs[previousSongIndex].ID, ToSong: ec.song.ID,
					FromVoice: previousVoice, ToVoice: ec.chair.Voice,
					Required: need, Window: ec.song.GapBefore,
				}
			}
			previousVoice = ec.chair.Voice
			previousSongIndex = ec.songIndex
		}
		assignment.Covers = len(assignment.Seats)
		report.Assignments = append(report.Assignments, assignment)
	}
	report.BorrowedCount = len(report.Assignments)
	report.AllFilled = report.FilledSeats == report.EmptySeats
	return report
}

// immediatePrior reports the guest's chair in the song directly before
// songIndex, when one exists; anything earlier breaks adjacency.
func (s *solver) immediatePrior(choices []choice, neighbor, songIndex int) (lastSlot, bool) {
	for _, c := range choices {
		if c.neighbor != neighbor {
			continue
		}
		ec := s.chairs[c.chair]
		if ec.songIndex == songIndex-1 {
			return lastSlot{voice: ec.chair.Voice, songIndex: ec.songIndex}, true
		}
	}
	return lastSlot{}, false
}

func (s *solver) unfilledReason(ec emptyChair) string {
	qualified := s.eligibleFor(ec)
	if len(qualified) == 0 {
		return "no_eligible_neighbour"
	}
	// Reconstruct each qualified guest's situation in the chosen arrangement.
	last := make(map[int]lastSlot)
	for _, c := range s.currentChoices {
		if c.neighbor < 0 {
			continue
		}
		other := s.chairs[c.chair]
		last[c.neighbor] = lastSlot{voice: other.chair.Voice, songIndex: other.songIndex}
	}
	for _, n := range qualified {
		prior, used := last[n]
		if !used {
			// An unused qualified guest could have taken this seat, so the
			// seat stayed empty only because filling it was unnecessary under
			// the minimum-borrower objective (it cannot happen when the seat
			// is genuinely unfilled, but kept as a defensive label).
			return "left_empty_to_minimise_borrowers"
		}
		if prior.songIndex == ec.songIndex {
			continue // blocked by same-song one-chair rule
		}
		if ec.songIndex != prior.songIndex+1 {
			continue // adjacency broken by an intervening song
		}
		gap := s.program.Songs[ec.songIndex].GapBefore
		if s.neighbors[n].moveTime(prior.voice, ec.chair.Voice) > gap {
			continue // change window too short
		}
		return "left_empty_to_minimise_borrowers"
	}
	return "blocked_by_same_song_or_change_window"
}

func (s *solver) eligibleFor(ec emptyChair) []int {
	result := make([]int, 0)
	for n := range s.neighbors {
		fit := s.neighbors[n].fit(ec.chair)
		if fit == "home" || fit == "cover" {
			result = append(result, n)
		}
	}
	return result
}

func fitRank(label string) int {
	switch label {
	case "home":
		return 0
	case "cover":
		return 1
	case "out_of_range":
		return 2
	default:
		return 3
	}
}
