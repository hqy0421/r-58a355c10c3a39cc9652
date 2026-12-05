package brief

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

var ErrNoteMissing = errors.New("stage note not found")
var ErrNoteLimit = errors.New("remove an old stage note before adding another")

const notesPerEdition = 64
const notesTotal = 4000
const notesBytes = 8 << 20

type Note struct {
	ID      int    `json:"id"`
	SongID  string `json:"song_id"`
	Desk    string `json:"desk"`
	Message string `json:"message"`
	Done    bool   `json:"done"`
}

type noteFile struct {
	Version int               `json:"version"`
	Next    int               `json:"next"`
	Notes   map[string][]Note `json:"notes"`
}

type Notebook struct {
	mu   sync.Mutex
	path string
	view noteFile
}

func OpenNotes(path string) (*Notebook, error) {
	notebook := &Notebook{path: path, view: noteFile{Version: 1, Next: 1, Notes: make(map[string][]Note)}}
	input, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		return notebook, nil
	}
	if err != nil {
		return nil, err
	}
	defer input.Close()
	reader := io.LimitReader(input, notesBytes+1)
	raw, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if len(raw) > notesBytes {
		return nil, errors.New("stage notebook is too large")
	}
	if err := json.Unmarshal(raw, &notebook.view); err != nil {
		return nil, fmt.Errorf("read stage notes: %w", err)
	}
	if err := notebook.view.validate(); err != nil {
		return nil, err
	}
	return notebook, nil
}

func (f noteFile) validate() error {
	if f.Version != 1 || f.Next <= 0 || f.Notes == nil {
		return errors.New("stage notebook uses an unknown format")
	}
	known := make(map[int]bool)
	for _, group := range f.Notes {
		if len(group) > notesPerEdition {
			return ErrNoteLimit
		}
		for _, note := range group {
			if note.ID <= 0 || note.ID >= f.Next || known[note.ID] {
				return errors.New("stage notebook repeats or has an invalid note ID")
			}
			if err := validNote(note); err != nil {
				return err
			}
			known[note.ID] = true
		}
	}
	if len(known) > notesTotal {
		return ErrNoteLimit
	}
	return nil
}

func validNote(note Note) error {
	if note.Desk != "front" && note.Desk != "backstage" && note.Desk != "accompanist" {
		return errors.New("choose a known stage desk")
	}
	if err := label(note.SongID, "song", 64, false); err != nil {
		return err
	}
	return label(note.Message, "note", 240, true)
}

func editionKey(plan string, revision int) string {
	return plan + "/" + strconv.Itoa(revision)
}

func (n *Notebook) List(plan string, revision int) []Note {
	n.mu.Lock()
	defer n.mu.Unlock()
	key := editionKey(plan, revision)
	return append([]Note{}, n.view.Notes[key]...)
}

func (n *Notebook) Add(plan string, revision int, note Note) (Note, error) {
	note.Message = strings.TrimSpace(note.Message)
	if err := validNote(note); err != nil {
		return Note{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	key := editionKey(plan, revision)
	current := n.view.Notes[key]
	if len(current) >= notesPerEdition {
		return Note{}, ErrNoteLimit
	}
	note.ID, note.Done = n.view.Next, false
	if err := n.save(key, append(slices.Clone(current), note), n.view.Next+1); err != nil {
		return Note{}, err
	}
	return note, nil
}

func (n *Notebook) Edit(plan string, revision, id int, done *bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	key := editionKey(plan, revision)
	rows := slices.Clone(n.view.Notes[key])
	index := slices.IndexFunc(rows, func(row Note) bool { return row.ID == id })
	if index < 0 {
		return ErrNoteMissing
	}
	if done == nil {
		rows = slices.Delete(rows, index, index+1)
	} else if rows[index].Done == *done {
		return nil
	} else {
		rows[index].Done = *done
	}
	return n.save(key, rows, n.view.Next)
}

func (n *Notebook) save(key string, rows []Note, next int) error {
	copy := make(map[string][]Note, len(n.view.Notes)+1)
	for group, existing := range n.view.Notes {
		if group != key {
			copy[group] = existing
		}
	}
	if len(rows) > 0 {
		copy[key] = rows
	}
	candidate := noteFile{Version: 1, Next: next, Notes: copy}
	if err := candidate.validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(candidate)
	if err != nil {
		return err
	}
	if len(raw) > notesBytes {
		return ErrNoteLimit
	}
	file, err := os.CreateTemp(filepath.Dir(n.path), ".stage-notes-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := replaceContents(file, n.path, raw); err != nil {
		return err
	}
	n.view = candidate
	return nil
}

func replaceContents(file *os.File, path string, body []byte) error {
	if _, err := file.Write(body); err != nil {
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
	return os.Rename(file.Name(), path)
}
