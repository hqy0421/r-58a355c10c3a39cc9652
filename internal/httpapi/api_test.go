package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"choircarry/internal/ledger"
	"choircarry/internal/model"
)

func fixture(t *testing.T) model.Program {
	t.Helper()
	raw, err := os.ReadFile("../../examples/evening.json")
	if err != nil {
		t.Fatal(err)
	}
	var p model.Program
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func exchange(t *testing.T, handler http.Handler, method, path, body string, code int, result any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != code {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, code, w.Body)
	}
	if result != nil {
		if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
}

func TestPublishWithdrawAndReadCallsAfterReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concert.json")
	store, err := ledger.Open(path, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	program := fixture(t)
	app := New(program, store)

	var preview model.Plan
	exchange(t, app, "POST", "/plans/preview", `{}`, 200, &preview)
	if preview.Score != (model.Score{}) || len(preview.Lineups) != 3 {
		t.Fatalf("expected a complete home-voice plan: %+v", preview)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("preview unexpectedly affected storage: %v", err)
	}

	var entry ledger.Entry
	exchange(t, app, "POST", "/plans", `{}`, 201, &entry)
	if entry.ID == "" {
		t.Fatal("issue did not return a plan ID")
	}
	resource := "/plans/" + entry.ID
	exchange(t, app, "POST", resource+"/withdrawals", `{"singer_id":"vera"}`, 201, &entry)
	if len(entry.Withdrawals) != 1 {
		t.Fatalf("wrong number of revisions: %+v", entry)
	}
	report := entry.Withdrawals[0]
	if len(report.Changes) != 2 || len(report.NewGaps) != 1 || report.NewGaps[0].SongID != "lantern" ||
		report.NewGaps[0].Eligible != 0 || report.Plan.Score.ChangedSeats != 2 ||
		report.Plan.Score.VoiceSwitches != 1 || report.Plan.Score.Covers != 1 {
		t.Fatalf("invalid withdrawal: %+v", report)
	}
	if len(report.Plan.Transitions) != 1 || report.Plan.Transitions[0].Required != 12 {
		t.Fatalf("expected switch exactly at the interval limit: %+v", report.Plan.Transitions)
	}
	exchange(t, app, "POST", resource+"/withdrawals", `{"singer_id":"vera"}`, 422, nil)

	reopened, err := ledger.Open(path, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	app = New(program, reopened)
	var calls callsResponse
	exchange(t, app, "GET", resource+"/calls/lina", "", 200, &calls)
	if calls.Revision != 1 || len(calls.Calls) != 3 || calls.Calls[0].Action != "enter" ||
		calls.Calls[1].Action != "hold" || calls.Calls[2].Action != "switch" ||
		calls.Calls[2].Required != 12 || calls.Calls[2].Voice != "S" {
		t.Fatalf("unexpected calls: %+v", calls)
	}

	exchange(t, app, "POST", resource+"/withdrawals", `{"singer_id":"kai"}`, 201, &entry)
	latest, absent := entry.Current()
	if len(entry.Withdrawals) != 2 || !slices.Equal(absent, []string{"vera", "kai"}) ||
		len(entry.Withdrawals[1].NewGaps) != 2 || latest.Score.Gaps != 3 ||
		entry.Issued.Score.Gaps != 0 || entry.Issued.Lineups[0].Placements[0].SingerID != "vera" {
		t.Fatalf("withdrawals did not accumulate, or original was overwritten: %+v", entry)
	}
}

func TestPreviewValidatesBodyAndDirectedPins(t *testing.T) {
	program := fixture(t)
	store, err := ledger.Open(filepath.Join(t.TempDir(), "plans.json"), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	app := New(program, store)
	for _, invalid := range []string{`null`, `{"pinns":[]}`, `{}{}`} {
		exchange(t, app, "POST", "/plans/preview", invalid, 400, nil)
	}
	exchange(t, app, "POST", "/plans/preview",
		`{"pins":[{"song_id":"lantern","chair_id":"top","singer_id":"lina"}]}`, 422, nil)
	var result model.Plan
	exchange(t, app, "POST", "/plans/preview",
		`{"pins":[{"song_id":"lantern","chair_id":"inner","singer_id":"ren"},{"song_id":"river","chair_id":"answer","singer_id":"ren"}]}`, 200, &result)
	if result.Score.Gaps != 0 || len(result.Transitions) != 1 ||
		result.Transitions[0].Required != 9 || result.Transitions[0].FromVoice != "A" {
		t.Fatalf("wrong directional change: %+v", result)
	}
	exchange(t, app, "POST", "/plans/preview",
		`{"pins":[{"song_id":"river","chair_id":"inner","singer_id":"ren"},{"song_id":"coda","chair_id":"answer","singer_id":"ren"}]}`, 200, &result)
}
