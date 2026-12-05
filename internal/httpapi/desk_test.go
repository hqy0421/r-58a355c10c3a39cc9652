package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"choircarry/internal/brief"
	"choircarry/internal/ledger"
	"choircarry/internal/model"
)

func stageFixture(t *testing.T) (http.Handler, string) {
	t.Helper()
	raw, err := os.ReadFile("../../examples/evening.json")
	if err != nil {
		t.Fatal(err)
	}
	var p model.Program
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	setup, err := brief.ReadSetup("../../examples/evening-stage.json", p)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir()
	notes, err := brief.OpenNotes(filepath.Join(path, "stage-notes.json"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := ledger.Open(filepath.Join(path, "plans.json"), "venue-test")
	if err != nil {
		t.Fatal(err)
	}
	return Desk(p, store, setup, notes), path
}

func route(t *testing.T, app http.Handler, method, path, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	result := httptest.NewRecorder()
	app.ServeHTTP(result, request)
	if result.Code != want {
		t.Fatalf("%s %s code %d, want %d: %s", method, path, result.Code, want, result.Body.String())
	}
	return result
}

func asJSON[T any](t *testing.T, output io.Reader) T {
	t.Helper()
	var content T
	if err := json.NewDecoder(output).Decode(&content); err != nil {
		t.Fatal(err)
	}
	return content
}

func TestStageVersionsAndPrintData(t *testing.T) {
	app, _ := stageFixture(t)
	route(t, app, "POST", "/plans", "{}", http.StatusCreated)
	route(t, app, "POST", "/plans/plan-0001/withdrawals", `{"singer_id":"vera"}`, http.StatusCreated)
	current := asJSON[brief.Runbook](t, route(t, app, "GET", "/plans/plan-0001/runbook", "", 200).Body)
	issued := asJSON[brief.Runbook](t, route(t, app, "GET", "/plans/plan-0001/runbook?revision=0", "", 200).Body)
	if current.Revision != 1 || issued.Revision != 0 || current.Score.Gaps != 1 || issued.Score.Gaps != 0 {
		t.Fatalf("wrong edition data: current %v, issued %v", current.Score, issued.Score)
	}
	if current.Songs[1].Start != "19:32:27" || current.EndsAt != "19:37:06" {
		t.Fatalf("wrong clock: %+v", current)
	}
	csv := route(t, app, "GET", "/plans/plan-0001/casting.csv?revision=0&song=lantern", "", 200)
	if !strings.Contains(csv.Body.String(), "Vera") || strings.Contains(csv.Body.String(), "Homeward Coda") {
		t.Fatalf("unexpected song export: %s", csv.Body.String())
	}
	cue := route(t, app, "GET", "/plans/plan-0001/cues.csv", "", 200)
	if !strings.Contains(cue.Body.String(), "19:32:27") {
		t.Fatalf("missing cue clock: %s", cue.Body.String())
	}
	diff := route(t, app, "GET", "/plans/plan-0001/compare?revision=1&against=0", "", 200)
	if !strings.Contains(diff.Body.String(), `"newly_empty":1`) {
		t.Errorf("report missing new gap: %s", diff.Body.String())
	}
	route(t, app, "GET", "/plans/plan-0001/runbook?revision=1&revision=0", "", 400)
	route(t, app, "GET", "/plans/plan-0001/runbook?revision=9", "", 404)
}

func TestCrewNotesApplyToTheirEditionOnly(t *testing.T) {
	app, path := stageFixture(t)
	route(t, app, "POST", "/plans", "{}", 201)
	route(t, app, "POST", "/plans/plan-0001/notes?revision=0",
		`{"song_id":"river","desk":"front","message":"Leave the aisle open"}`, 201)
	route(t, app, "POST", "/plans/plan-0001/withdrawals", `{"singer_id":"vera"}`, 201)
	list := route(t, app, "GET", "/plans/plan-0001/notes", "", 200)
	if list.Body.String() != "[]\n" {
		t.Fatalf("note leaked between editions: %s", list.Body)
	}
	route(t, app, "PATCH", "/plans/plan-0001/notes/1", `{"done":true}`, 404)
	route(t, app, "PATCH", "/plans/plan-0001/notes/1?revision=0", `{"done":false}`, 200)
	route(t, app, "PATCH", "/plans/plan-0001/notes/1?revision=0", `{"done":true}`, 200)
	reopened, err := brief.OpenNotes(filepath.Join(path, "stage-notes.json"))
	if err != nil {
		t.Fatal(err)
	}
	notes := reopened.List("plan-0001", 0)
	if len(notes) != 1 || !notes[0].Done || notes[0].SongID != "river" {
		t.Fatalf("unexpected notes after reopen: %v", notes)
	}
	route(t, app, "DELETE", "/plans/plan-0001/notes/1?revision=0", "", 200)
	route(t, app, "POST", "/plans/plan-0001/notes", `{"song_id":"missing","desk":"front","message":"not related"}`, 422)
}

func TestStudioServesEmbeddedAppAndReadOnlyRoster(t *testing.T) {
	app, _ := stageFixture(t)
	route(t, app, "GET", "/", "", http.StatusTemporaryRedirect)
	ui := route(t, app, "GET", "/studio/", "", 200)
	if !strings.Contains(ui.Body.String(), "Stage book") {
		t.Fatal("studio is not serving its entry page")
	}
	script := route(t, app, "GET", "/studio/app.mjs", "", 200)
	if script.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("module MIME mismatch: %s", script.Header().Get("Content-Type"))
	}
	route(t, app, "GET", "/studio/ledger.json", "", 404)
	roster := route(t, app, "GET", "/program/songs/lantern/chairs/top", "", 200)
	if !strings.Contains(roster.Body.String(), `"low_miss":0,"high_miss":4`) {
		t.Fatalf("did not expose the actual singer's range shortfall: %s", roster.Body.String())
	}
}
