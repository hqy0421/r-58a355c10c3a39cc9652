// Package loan plans temporary singer loans from a neighbouring choir.
//
// A loan fills chairs that are empty after withdrawals from the home choir.
// It never rewrites a published plan: the home choir's remaining placements
// are treated as fixed, and only empty chairs of the selected adjacent songs
// are offered to guest singers. A guest is bounded by the same rules as a
// home singer: MIDI range, approved home/cover voices, one chair per song,
// and a voice change between adjacent songs only when the interval is long
// enough for that singer's directed move (or generic switch) rule.
package loan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"choircarry/internal/model"
)

const maxRosterBytes = 32 << 10

var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)

// Neighbor is a singer available on loan from another choir.
type Neighbor struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	Choir         string           `json:"choir,omitempty"`
	Home          string           `json:"home"`
	Covers        []string         `json:"covers"`
	Range         model.Range      `json:"range"`
	SwitchSeconds int              `json:"switch_seconds"`
	Moves         []model.MoveRule `json:"moves,omitempty"`
}

// Roster is the external neighbouring-choir roster file.
type Roster struct {
	Title     string     `json:"title"`
	Neighbors []Neighbor `json:"neighbors"`
}

func (n Neighbor) qualified(voice string) bool {
	if n.Home == voice {
		return true
	}
	for _, cover := range n.Covers {
		if cover == voice {
			return true
		}
	}
	return false
}

// fit mirrors eligibility.Classify for a guest: a chair must be inside the
// singer's range and use an approved voice.
func (n Neighbor) fit(chair model.Chair) string {
	if !n.Range.Contains(chair.Range) {
		return "out_of_range"
	}
	if n.Home == chair.Voice {
		return "home"
	}
	for _, cover := range n.Covers {
		if cover == chair.Voice {
			return "cover"
		}
	}
	return "unapproved_voice"
}

// moveTime is the guest-specific time to change voices, mirroring
// carry.RequiredTime: a directed move wins, otherwise the generic switch.
func (n Neighbor) moveTime(from, to string) int {
	if from == to {
		return 0
	}
	for _, rule := range n.Moves {
		if rule.From == from && rule.To == to {
			return rule.Seconds
		}
	}
	return n.SwitchSeconds
}

func (n Neighbor) validate(seen map[string]bool) error {
	if !identifier.MatchString(n.ID) || seen[n.ID] || strings.TrimSpace(n.Name) == "" {
		return fmt.Errorf("invalid or repeated neighbour singer %q", n.ID)
	}
	seen[n.ID] = true
	if !identifier.MatchString(n.Home) || !n.Range.Valid() ||
		n.SwitchSeconds < 0 || n.SwitchSeconds > 3600 {
		return fmt.Errorf("invalid voice, range or movement time for neighbour %q", n.ID)
	}
	voices := map[string]bool{n.Home: true}
	for _, voice := range n.Covers {
		if !identifier.MatchString(voice) || voices[voice] {
			return fmt.Errorf("invalid or repeated cover %q for neighbour %q", voice, n.ID)
		}
		voices[voice] = true
	}
	seenMove := make(map[[2]string]bool)
	for _, move := range n.Moves {
		key := [2]string{move.From, move.To}
		if !voices[move.From] || !voices[move.To] || move.From == move.To ||
			seenMove[key] || move.Seconds < 0 || move.Seconds > 3600 {
			return fmt.Errorf("invalid or repeated move %q to %q for neighbour %q", move.From, move.To, n.ID)
		}
		seenMove[key] = true
	}
	return nil
}

// ReadRoster loads and validates a neighbouring-choir roster file.
func ReadRoster(path string) (*Roster, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxRosterBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxRosterBytes {
		return nil, errors.New("neighbour roster file is too large")
	}
	if len(raw) == 0 {
		return nil, fs.ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var roster Roster
	if err := decoder.Decode(&roster); err != nil {
		return nil, fmt.Errorf("read neighbour roster: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return nil, errors.New("neighbour roster file must contain a single object")
	}
	if err := roster.validateSelf(); err != nil {
		return nil, err
	}
	return &roster, nil
}

// validateSelf checks fields that do not depend on the home program.
func (r Roster) validateSelf() error {
	if strings.TrimSpace(r.Title) == "" {
		return errors.New("neighbour roster needs a title")
	}
	if len(r.Neighbors) == 0 {
		return errors.New("neighbour roster needs at least one singer")
	}
	if len(r.Neighbors) > 32 {
		return errors.New("neighbour roster allows at most 32 singers")
	}
	seen := make(map[string]bool)
	for i := range r.Neighbors {
		if err := r.Neighbors[i].validate(seen); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks the roster against the home program, so a guest cannot
// share an ID with a home singer and silently shadow them.
func (r Roster) Validate(home model.Program) error {
	if err := r.validateSelf(); err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, singer := range home.Singers {
		seen[singer.ID] = true
	}
	for i := range r.Neighbors {
		if err := r.Neighbors[i].validate(seen); err != nil {
			return err
		}
	}
	return nil
}
