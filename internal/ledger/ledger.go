package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"choircarry/internal/model"
	"choircarry/internal/recovery"
)

var (
	ErrMissing  = errors.New("published plan not found")
	ErrConflict = errors.New("published plan changed during withdrawal")
)

type Entry struct {
	ID          string            `json:"id"`
	Pins        []model.Pin       `json:"pins"`
	Issued      model.Plan        `json:"issued"`
	Withdrawals []recovery.Report `json:"withdrawals"`
}

func (e Entry) Current() (model.Plan, []string) {
	if len(e.Withdrawals) == 0 {
		return e.Issued, nil
	}
	last := e.Withdrawals[len(e.Withdrawals)-1]
	return last.Plan, last.Excluded
}

type contents struct {
	Version     int              `json:"version"`
	ProgramHash string           `json:"program_sha256"`
	Next        int              `json:"next"`
	Plans       map[string]Entry `json:"plans"`
}

type Ledger struct {
	mu   sync.Mutex
	path string
	data contents
}

func Open(path, programHash string) (*Ledger, error) {
	initial := contents{Version: 1, ProgramHash: programHash, Next: 1, Plans: make(map[string]Entry)}
	l := &Ledger{path: path, data: initial}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	var existing contents
	if err := json.Unmarshal(raw, &existing); err != nil {
		return nil, fmt.Errorf("read published plans: %w", err)
	}
	if existing.Version != 1 || existing.ProgramHash != programHash ||
		existing.Next < 1 || existing.Plans == nil {
		return nil, errors.New("ledger has an unsupported format or belongs to a different program")
	}
	l.data = existing
	return l, nil
}

func (l *Ledger) Get(id string) (Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.data.Plans[id]
	if !ok {
		return Entry{}, ErrMissing
	}
	return entry, nil
}

func (l *Ledger) Issue(pins []model.Pin, plan model.Plan) (Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := Entry{
		ID: fmt.Sprintf("plan-%04d", l.data.Next), Pins: append([]model.Pin{}, pins...),
		Issued: plan, Withdrawals: make([]recovery.Report, 0),
	}
	if _, exists := l.data.Plans[entry.ID]; exists {
		return Entry{}, errors.New("ledger plan counter would overwrite an existing plan")
	}
	if err := l.save(entry, l.data.Next+1); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

func (l *Ledger) Append(id string, revision int, report recovery.Report) (Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, exists := l.data.Plans[id]
	if !exists {
		return Entry{}, ErrMissing
	}
	if len(entry.Withdrawals) != revision {
		return Entry{}, ErrConflict
	}
	entry.Withdrawals = append(slices.Clone(entry.Withdrawals), report)
	if err := l.save(entry, l.data.Next); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// A publication becomes visible in memory only after its file has been replaced.
func (l *Ledger) save(entry Entry, next int) error {
	candidate := contents{
		Version: l.data.Version, ProgramHash: l.data.ProgramHash, Next: next,
		Plans: make(map[string]Entry, len(l.data.Plans)+1),
	}
	for id, saved := range l.data.Plans {
		candidate.Plans[id] = saved
	}
	candidate.Plans[entry.ID] = entry

	file, err := os.CreateTemp(filepath.Dir(l.path), ".choircarry-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := json.NewEncoder(file).Encode(candidate); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), l.path); err != nil {
		return err
	}
	l.data = candidate
	return nil
}
