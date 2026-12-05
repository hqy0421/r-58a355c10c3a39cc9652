# ChoirCarry

ChoirCarry casts an already ordered concert. It checks every chair against a singer's MIDI range and voice qualifications, links lineups across short breaks, and gives the conductor a revised casting when someone withdraws.

## Run locally

Use Go 1.22 or later. The service uses the standard library and the supplied concert is synthetic.

```sh
go test ./...
go run ./cmd/choircarry -program examples/evening.json -ledger var/plans.json
```

The default listener is `127.0.0.1:8080`. Use one server process per ledger file. The plan history survives an ordinary process restart. Use a fresh ledger path when changing the program. The service is for a trusted local conductor workflow and has no authentication.

## Concert desk

Open `http://127.0.0.1:8080/studio/` for the current program, eligibility details, casting preview, publications and stage book. Include the stage timings file if you have rehearsal durations and cues to pass on.

```sh
go run ./cmd/choircarry -program examples/evening.json -ledger var/plans.json -stage examples/evening-stage.json
```

The stage book can open the original publication or a later withdrawal revision. Compare any two editions, filter the casting by song, print cue sheets, or export casting and cue CSV. A stage timings file adds predicted wall-clock starts alongside the existing intervals. Crew notes belong to a desk and a publication edition, with an optional song. The concert desk can close those notes independently of the casting. Notes share the ledger directory and use the suffix `.stage-notes.json`.

New read interfaces include `GET /plans`, `GET /plans/{id}/runbook?revision=0`, the matching `casting.csv` and `cues.csv` downloads, and `GET /plans/{id}/compare?revision=1&against=0`. Use the stage desk for adding or closing crew notes.

## Plan and publish

```sh
base=http://127.0.0.1:8080
curl -fsS "$base/program"
curl -fsS -H 'Content-Type: application/json' -d '{}' "$base/plans/preview"
curl -fsS -H 'Content-Type: application/json' -d '{}' "$base/plans"
```

Use the returned ID for the next requests. A new ledger starts at `plan-0001`.

```sh
curl -fsS -H 'Content-Type: application/json' \
  -d '{"singer_id":"vera"}' "$base/plans/plan-0001/withdrawals"
curl -fsS "$base/plans/plan-0001"
curl -fsS "$base/plans/plan-0001/calls/lina"
```

The initial sample covers all eight chairs. After Vera withdraws, Lantern Round's soprano chair is empty and Lina replaces Vera in Homeward Coda. Lina's call sequence is enter, hold, switch. The replacement needs all 12 seconds available before the coda. The original Vera assignments remain available in `issued`. A further withdrawal excludes both departing singers and reports changes against the latest plan.

## Request contract

| Method and route | Body | Result |
| --- | --- | --- |
| GET /program | | Program in concert order |
| POST /plans/preview | Object with optional `pins` | Proposed plan |
| POST /plans | Same as preview | Stored entry and Location header |
| GET /plans/{id} | | First issue and all withdrawal revisions |
| POST /plans/{id}/withdrawals | `{"singer_id":"vera"}` | Updated entry with gap and assignment changes |
| GET /plans/{id}/calls/{singer} | | Latest revision number and every song's action for the singer |

Pins are hard casting requests, for example `{"pins":[{"song_id":"lantern","chair_id":"inner","singer_id":"ren"}]}`. A pin cannot bypass voice, range or timing rules. A withdrawal releases the departing singer's pins and retains everyone else's. A concurrent withdrawal based on a stale revision returns 409. Read the latest entry before retrying. A repeated withdrawal in the current revision and invalid pins return 422. An invalid JSON object returns 400. Unknown ledger entries and call-sheet singers return 404.

A chair's `range` is the lowest and highest notes required, inclusive. The singer's own range must contain it. Their `home` voice is qualified by default and `covers` lists other approved roles. The same voice can have two separate chairs. A singer may occupy one chair per song.

`gap_before_seconds` describes the time after the preceding song. A singer who performs in both adjacent songs keeps the same voice freely or changes voices when the interval meets their directed move rule. `switch_seconds` is the fallback. Missing a song breaks that adjacency. Personal calls give the action at each song's start, including exit/off when the singer does not perform there.

The exact planner minimizes empty chairs, then changed chairs on withdrawal, then voice changes, then cover assignments. It breaks remaining ties deterministically using song chair order and singer ID. The solver enumerates arrangements and has a fixed operation budget for small choirs. If the budget is exhausted it returns 422 and issues no partial result. Input limits are 24 songs, 32 singers and eight chairs per song. Dense inputs can hit the planning budget well below those limits.

An empty chair records the count of active, individually qualified singers and whether they are occupied in that song or blocked by adjacent changes in the selected arrangement. The reason describes the selected arrangement. It does not assert that a single seat was individually impossible in every feasible plan.
