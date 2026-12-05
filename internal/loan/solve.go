package loan

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"choircarry/internal/model"
)

// CandidateFit describes one guest against one empty chair.
type CandidateFit struct {
	SingerID     string `json:"singer_id"`
	Name         string `json:"name"`
	Choir        string `json:"choir,omitempty"`
	Home         string `json:"home"`
	Fit          string `json:"fit"` // home | cover | out_of_range | unapproved_voice
	LowMiss      int    `json:"low_miss"`
	HighMiss     int    `json:"high_miss"`
	MoveRequired int    `json:"move_required_seconds,omitempty"`
	MoveWindow   int    `json:"move_window_seconds,omitempty"`
	TimingOK     bool   `json:"timing_ok"`
	AssignedSeat string `json:"assigned_seat,omitempty"`
}

// ChairReport lists every guest type that can fill a chair and why others
// cannot, then records the selected loan (if any).
type ChairReport struct {
	SongID      string         `json:"song_id"`
	SongTitle   string         `json:"song_title"`
	ChairID     string         `json:"chair_id"`
	Voice       string         `json:"voice"`
	Required    model.Range    `json:"required"`
	GapWindow   int            `json:"gap_before_seconds"`
	HomeCount   int            `json:"home_count"`
	CoverCount  int            `json:"cover_count"`
	OutOfRange  int            `json:"out_of_range_count"`
	Unapproved  int            `json:"unapproved_count"`
	Filled      bool           `json:"filled"`
	AssignedTo  string         `json:"assigned_to,omitempty"`
	AssignedFit string         `json:"assigned_fit,omitempty"`
	Reason      string         `json:"reason,omitempty"`
	Candidates  []CandidateFit `json:"candidates"`
}

// Assignment is one borrowed singer's complete route across the set.
type Assignment struct {
	SingerID  string     `json:"singer_id"`
	Name      string     `json:"name"`
	Choir     string     `json:"choir,omitempty"`
	Home      string     `json:"home"`
	Seats     []SeatSlot `json:"seats"`
	Covers    int        `json:"covers_seats"`
	VoiceMove *MoveNote  `json:"voice_move,omitempty"`
}

// SeatSlot is one chair a borrowed singer occupies.
type SeatSlot struct {
	SongID    string `json:"song_id"`
	SongTitle string `json:"song_title"`
	ChairID   string `json:"chair_id"`
	Voice     string `json:"voice"`
	Fit       string `json:"fit"`
}

// MoveNote records an actual cross-song voice change for a borrowed singer.
type MoveNote struct {
	FromSong  string `json:"from_song"`
	ToSong    string `json:"to_song"`
	FromVoice string `json:"from_voice"`
	ToVoice   string `json:"to_voice"`
	Required  int    `json:"required_seconds"`
	Window    int    `json:"window_seconds"`
}

// Report is the full loan recommendation for the selected adjacent songs.
type Report struct {
	ProgramTitle   string `json:"program_title"`
	NeighbourTitle string `json:"neighbour_title"`
	// Exact is false when the search budget was hit before every arrangement
	// was enumerated; the figures are then the best seen, not a proven optimum.
	Exact         bool          `json:"exact"`
	Withdrawn     []string      `json:"withdrawn"`
	SongIDs       []string      `json:"song_ids"`
	EmptySeats    int           `json:"empty_seats"`
	FilledSeats   int           `json:"filled_seats"`
	RemainingGaps []model.Seat  `json:"remaining_gaps"`
	BorrowedCount int           `json:"borrowed_count"`
	AllFilled     bool          `json:"all_filled"`
	Chairs        []ChairReport `json:"chairs"`
	Assignments   []Assignment  `json:"assignments"`
}

type emptyChair struct {
	songIndex int
	song      model.Song
	chair     model.Chair
}

// choice is the neighbour index assigned to a chair, or -1 to leave it empty.
type choice struct {
	chair    int
	neighbor int
}

type lastSlot struct {
	voice     string
	songIndex int
}

type solver struct {
	ctx       context.Context
	program   model.Program
	neighbors []Neighbor
	chairs    []emptyChair
	// eligible[i] holds neighbour indices that can occupy chair i (range+voice).
	eligible       [][]int
	currentChoices []choice
	steps          int
}

const searchBudget = 2_000_000

// Plan builds the loan report. Empty chairs are supplied by the caller from
// the withdrawal-derived plan; only those inside the selected adjacent songs
// are considered.
func Plan(ctx context.Context, p model.Program, roster Roster, withdrawn []string, songSet []string, gaps []model.Gap) (Report, error) {
	if err := roster.Validate(p); err != nil {
		return Report{}, err
	}
	indexByID := make(map[string]int)
	for i, song := range p.Songs {
		if _, dup := indexByID[song.ID]; dup {
			return Report{}, fmt.Errorf("duplicate song id %q", song.ID)
		}
		indexByID[song.ID] = i
	}
	chosen := make([]int, 0, len(songSet))
	for _, id := range songSet {
		index, ok := indexByID[id]
		if !ok {
			return Report{}, fmt.Errorf("selected song %q is not in the program", id)
		}
		chosen = append(chosen, index)
	}
	if len(chosen) < 1 {
		return Report{}, errors.New("select at least one song to staff")
	}
	slices.Sort(chosen)
	for i := 1; i < len(chosen); i++ {
		if chosen[i] != chosen[i-1]+1 {
			return Report{}, errors.New("selected songs must be adjacent in program order")
		}
	}
	inSet := make(map[string]bool)
	for _, index := range chosen {
		inSet[p.Songs[index].ID] = true
	}

	s := &solver{ctx: ctx, program: p, neighbors: roster.Neighbors}
	for _, gap := range gaps {
		if !inSet[gap.SongID] {
			continue
		}
		song, ok := p.Song(gap.SongID)
		if !ok {
			return Report{}, fmt.Errorf("gap references unknown song %q", gap.SongID)
		}
		chair, ok := song.Chair(gap.ChairID)
		if !ok {
			return Report{}, fmt.Errorf("gap references unknown chair %q in %q", gap.ChairID, gap.SongID)
		}
		s.chairs = append(s.chairs, emptyChair{songIndex: indexByID[gap.SongID], song: song, chair: chair})
	}
	if len(s.chairs) == 0 {
		return Report{}, errors.New("the selected songs have no empty chairs to loan into")
	}

	s.eligible = make([][]int, len(s.chairs))
	for i, ec := range s.chairs {
		for n := range s.neighbors {
			fit := s.neighbors[n].fit(ec.chair)
			if fit == "home" || fit == "cover" {
				s.eligible[i] = append(s.eligible[i], n)
			}
		}
	}

	assignment, exact := s.search()
	s.currentChoices = assignment
	report := s.buildReport(roster, withdrawn, chosen, assignment)
	report.Exact = exact
	return report, nil
}

// search enumerates every feasible assignment. It returns the best choice and
// whether the whole space was explored; a false exact means the operation
// budget was hit and the result is only the best arrangement seen so far.
func (s *solver) search() ([]choice, bool) {
	best := make([]choice, len(s.chairs))
	for i := range best {
		best[i] = choice{chair: i, neighbor: -1}
	}
	path := make([]choice, 0, len(s.chairs))
	last := make(map[int]lastSlot)

	var dfs func(int) bool
	dfs = func(i int) bool {
		if err := s.ctx.Err(); err != nil {
			return true
		}
		s.steps++
		if s.steps > searchBudget {
			return true
		}
		if i == len(s.chairs) {
			if s.better(path, best) {
				best = slices.Clone(path)
			}
			return false
		}
		ec := s.chairs[i]
		options := append([]int{}, s.eligible[i]...)
		slices.SortFunc(options, func(a, b int) int { return strings.Compare(s.neighbors[a].ID, s.neighbors[b].ID) })
		for _, n := range options {
			if prior, used := last[n]; used {
				if prior.songIndex == ec.songIndex {
					// Same song: one singer cannot hold two chairs at once.
					continue
				}
				// Adjacent songs only: a missing intervening song breaks the
				// adjacency, and such a gap cannot be a timing-feasible move.
				if ec.songIndex != prior.songIndex+1 {
					continue
				}
				gap := s.program.Songs[ec.songIndex].GapBefore
				if s.neighbors[n].moveTime(prior.voice, ec.chair.Voice) > gap {
					continue
				}
			}
			path = append(path, choice{chair: i, neighbor: n})
			prior, hadPrior := last[n]
			last[n] = lastSlot{voice: ec.chair.Voice, songIndex: ec.songIndex}
			stop := dfs(i + 1)
			if hadPrior {
				last[n] = prior
			} else {
				delete(last, n)
			}
			path = path[:len(path)-1]
			if stop {
				return true
			}
		}
		// Leave the chair empty.
		path = append(path, choice{chair: i, neighbor: -1})
		stop := dfs(i + 1)
		path = path[:len(path)-1]
		return stop
	}
	exact := !dfs(0)
	return best, exact
}

// better ranks solutions by (1) most chairs filled, then (2) fewest distinct
// borrowed singers, then (3) fewest cross-song voice changes, then (4) the
// lexicographically smallest set of neighbour IDs for deterministic output.
func (s *solver) better(candidate, incumbent []choice) bool {
	cFilled, cBorrowed, cMoves := s.metrics(candidate)
	iFilled, iBorrowed, iMoves := s.metrics(incumbent)
	if cFilled != iFilled {
		return cFilled > iFilled
	}
	if cBorrowed != iBorrowed {
		return cBorrowed < iBorrowed
	}
	if cMoves != iMoves {
		return cMoves < iMoves
	}
	for i := range candidate {
		a, b := candidate[i].neighbor, incumbent[i].neighbor
		if a == b {
			continue
		}
		if a < 0 {
			return false
		}
		if b < 0 {
			return true
		}
		return strings.Compare(s.neighbors[a].ID, s.neighbors[b].ID) < 0
	}
	return false
}

func (s *solver) metrics(choices []choice) (filled, borrowed, moves int) {
	seen := make(map[int]bool)
	prevVoice := make(map[int]string)
	prevSong := make(map[int]int)
	for _, c := range choices {
		if c.neighbor < 0 {
			continue
		}
		filled++
		n := c.neighbor
		seen[n] = true
		ec := s.chairs[c.chair]
		if priorSong, ok := prevSong[n]; ok && ec.songIndex == priorSong+1 && prevVoice[n] != ec.chair.Voice {
			moves++
		}
		prevVoice[n] = ec.chair.Voice
		prevSong[n] = ec.songIndex
	}
	return filled, len(seen), moves
}
