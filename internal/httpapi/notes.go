package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"choircarry/internal/brief"
)

type newNote struct {
	SongID  string `json:"song_id"`
	Desk    string `json:"desk"`
	Message string `json:"message"`
}

type noteProgress struct {
	Done *bool `json:"done"`
}

func (s service) notesRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /plans/{id}/notes", s.listNotes)
	mux.HandleFunc("POST /plans/{id}/notes", s.addNote)
	mux.HandleFunc("PATCH /plans/{id}/notes/{note}", s.reviewNote)
	mux.HandleFunc("DELETE /plans/{id}/notes/{note}", s.removeNote)
}

func (s service) listNotes(w http.ResponseWriter, r *http.Request) {
	if entry, revision, ok := s.loadVersion(w, r); ok {
		writeJSON(w, http.StatusOK, s.notebook.List(entry.ID, revision))
	}
}

func (s service) addNote(w http.ResponseWriter, r *http.Request) {
	entry, revision, ok := s.loadVersion(w, r)
	if !ok {
		return
	}
	var input newNote
	if err := readJSON(w, r, &input); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if input.SongID != "" {
		if _, found := s.program.Song(input.SongID); !found {
			fail(w, http.StatusUnprocessableEntity, errors.New("choose a song in the current program"))
			return
		}
	}
	note, err := s.notebook.Add(entry.ID, revision,
		brief.Note{SongID: input.SongID, Desk: input.Desk, Message: input.Message})
	if err != nil {
		notesError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, note)
}

func (s service) reviewNote(w http.ResponseWriter, r *http.Request) {
	var input noteProgress
	if err := readJSON(w, r, &input); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if input.Done == nil {
		fail(w, http.StatusBadRequest, errors.New("set done to true or false"))
		return
	}
	s.editNote(w, r, input.Done)
}

func (s service) removeNote(w http.ResponseWriter, r *http.Request) {
	s.editNote(w, r, nil)
}

func (s service) editNote(w http.ResponseWriter, r *http.Request, done *bool) {
	entry, revision, ok := s.loadVersion(w, r)
	if !ok {
		return
	}
	id, err := strconv.Atoi(r.PathValue("note"))
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, errors.New("invalid stage note number"))
		return
	}
	if err := s.notebook.Edit(entry.ID, revision, id, done); err != nil {
		notesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.notebook.List(entry.ID, revision))
}

func notesError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, brief.ErrNoteMissing):
		fail(w, http.StatusNotFound, err)
	case errors.Is(err, brief.ErrNoteLimit):
		fail(w, http.StatusConflict, err)
	default:
		fail(w, http.StatusUnprocessableEntity, errors.New("could not modify stage notes: "+err.Error()))
	}
}
