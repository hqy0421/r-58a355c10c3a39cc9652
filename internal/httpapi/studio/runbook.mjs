import { api } from "./api.mjs";
import { crewNotes } from "./crew.mjs";
import { button, choices, detail, edition, element, node, range, scoreStrip, seconds, singerName, status, table } from "./elements.mjs";

const actions = { enter: "Enter", hold: "Hold position", exit: "Exit", switch: "Change voice", off: "Off" };
const reasons = {
  no_eligible_singer: "No eligible singer",
  all_eligible_singers_assigned: "Eligible singers already placed",
  adjacent_transition_conflict: "Not enough time for a voice change",
  unfilled: "Open in this assignment",
};

function callRows(song) {
  if (!song.calls.length) return node("p", "No stage movement in this song.", { class: "note" });
  return table(["Singer", "Action", "Voice", "Chair", "Time needed"],
    song.calls.map(call => [call.name, actions[call.action] ?? call.action, call.voice || "—", call.chair_id || "—",
      call.action === "switch" ? seconds(call.required_seconds ?? 0) : "—"]));
}

function stageSong(runbook, song, showChair) {
  const card = node("article", null, { class: "panel stage-song" });
  const title = node("div", null, { class: "section-title" });
  const when = song.starts_at ? song.starts_at + " – " + song.ends_at : seconds(song.gap_before_seconds) + " before";
  title.append(node("h3", song.number + ". " + song.title), node("span", when, { class: "badge" }));
  card.append(title);
  if (song.accompanist || song.cue) {
    const cue = node("div", null, { class: "cue" });
    if (song.accompanist) cue.append(node("p", "Accompanist · " + song.accompanist));
    if (song.cue) cue.append(node("p", song.cue));
    card.append(cue);
  }
  const seats = song.seats.map(seat => [
    seat.chair_id, seat.voice, range(seat.range), seat.name || "Open chair",
    reasons[seat.gap_reason] ?? "—",
    button("Check", () => showChair(song.id, seat.chair_id, runbook.plan_id, runbook.revision), "unprinted"),
  ]);
  card.append(table(["Chair", "Voice", "MIDI", "Singer", "Coverage", "Eligibility"], seats),
    detail("Stage calls", callRows(song)));
  return card;
}

function renderComparison(data, program) {
  const panel = node("div");
  const { comparison } = data;
  const touched = comparison.songs.filter(item => item.changes.length);
  if (!touched.length) {
    panel.append(node("p", "These editions assign the same singers to each chair.", { class: "note" }));
    return panel;
  }
  panel.append(node("p", edition(data.against) + " → " + edition(data.revision)));
  for (const song of touched) {
    panel.append(node("h4", song.title), node("p", song.newly_empty + " newly empty · " +
      song.newly_covered + " newly covered · " + song.recast + " reassigned", { class: "note" }));
    panel.append(table(["Chair", "Voice", "Before", "After"], song.changes.map(item =>
      [item.chair_id, item.voice, singerName(program, item.from), singerName(program, item.to)])));
  }
  return panel;
}

export function setupStage(program, showChair, refreshCatalog) {
  const selector = element("plan-select");
  const editions = element("revision-select");
  const against = element("against");
  const songs = element("song-focus");
  const notice = element("stage-status");
  const output = element("stage-result");
  const compare = element("comparison");
  const castCSV = element("casting-export");
  const cueCSV = element("cue-export");
  const print = element("print-cues");
  const form = element("withdraw");
  const singer = form.elements.singer;
  const withdrawButton = form.querySelector("button");
  let catalog = [];
  let current = null;
  let opening = 0;
  let checking = 0;
  let busy = false;
  const notes = crewNotes();

  function disableOutputs() {
    castCSV.hidden = cueCSV.hidden = true;
    print.disabled = true;
    element("stage-tools").hidden = true;
    current = null;
    output.replaceChildren();
    notes.close();
  }

  function setCatalog(entries) {
    catalog = entries;
    const keep = selector.value;
    choices(selector, [["", "Choose a plan"], ...entries.map(entry => [entry.id, entry.id])], keep);
    selector.disabled = !entries.length;
    if (!entries.length) status(notice, "Publish a lineup to open its stage book.");
  }

  function display() {
    if (!current) return;
    const activeSong = songs.value;
    const songsToDraw = current.songs.filter(song => !activeSong || song.id === activeSong);
    const cover = node("header", null, { class: "run-cover" });
    const plan = current.plan_id + " · " + edition(current.revision);
    cover.append(node("h3", current.program), node("p", plan));
    const facts = [current.venue, current.day, current.stage_lead ? "Stage lead " + current.stage_lead : null,
      current.ends_at ? "Expected end " + current.ends_at : null].filter(Boolean);
    if (facts.length) cover.append(node("p", facts.join(" · "), { class: "note" }));
    output.replaceChildren(cover, scoreStrip(current.score), ...songsToDraw.map(song => stageSong(current, song, showChair)));
    castCSV.href = api.casting(current.plan_id, current.revision, activeSong);
    cueCSV.href = api.cues(current.plan_id, current.revision);
    castCSV.hidden = cueCSV.hidden = false;
    print.disabled = false;
  }

  async function changeComparison() {
    const ticket = ++checking;
    compare.replaceChildren();
    if (!current) return;
    compare.append(node("p", "Comparing editions…", { class: "note" }));
    try {
      const data = await api.compare(current.plan_id, current.revision, Number(against.value));
      if (ticket === checking) compare.replaceChildren(renderComparison(data, program));
    } catch (error) {
      if (ticket === checking) compare.replaceChildren(node("p", error.message, { class: "error" }));
    }
  }

  async function open(id, revision) {
    const ticket = ++opening;
    ++checking;
    disableOutputs();
    if (!id) {
      status(notice, "Choose a published plan.");
      choices(editions, []);
      choices(songs, []);
      return;
    }
    selector.value = id;
    status(notice, "Reading " + id + "…");
    try {
      const snapshot = await api.plan(id);
      const latest = snapshot.withdrawals.length;
      const number = revision ?? latest;
      const run = await api.runbook(id, number);
      if (ticket !== opening) return;
      current = run;
      const options = Array.from({ length: latest + 1 }, (_, value) => [value, edition(value)]).reverse();
      choices(editions, options, number);
      choices(against, options, 0);
      choices(songs, [["", "Entire program"], ...run.songs.map(row => [row.id, row.title])]);
      const excluded = new Set(snapshot.withdrawals.at(-1)?.excluded ?? []);
      const eligible = program.singers.filter(member => !excluded.has(member.id));
      choices(singer, eligible.map(member => [member.id, member.name]));
      withdrawButton.disabled = busy || !eligible.length || number !== latest;
      status(notice, number === latest ? "Viewing the latest edition." : "Viewing a previous edition.");
      element("stage-context").textContent = id + " · " + edition(number);
      element("stage-tools").hidden = false;
      display();
      notes.open(run);
      await changeComparison();
    } catch (error) {
      if (ticket === opening) status(notice, error.message, true);
    }
  }

  selector.addEventListener("change", () => open(selector.value));
  editions.addEventListener("change", () => open(selector.value, Number(editions.value)));
  against.addEventListener("change", changeComparison);
  songs.addEventListener("change", display);
  print.addEventListener("click", () => {
    const closed = [...output.querySelectorAll("details:not([open])")];
    closed.forEach(section => { section.open = true; });
    window.print();
    closed.forEach(section => { section.open = false; });
  });
  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (!current || busy || withdrawButton.disabled || !singer.value) return;
    const id = current.plan_id;
    const affected = singerName(program, singer.value);
    const result = element("withdraw-result");
    if (!window.confirm("Report " + affected + " withdrawn from " + id + "?")) return;
    busy = true;
    withdrawButton.disabled = true;
    status(result, "Checking the revised lineup…");
    try {
      const updated = await api.withdraw(id, singer.value);
      await refreshCatalog();
      if (selector.value === id) await open(id, updated.withdrawals.length);
      status(result, affected + " was withdrawn. " + edition(updated.withdrawals.length) + " is now published.");
    } catch (error) {
      status(result, error.message, true);
      if (error.status === 409 && selector.value === id) {
        await refreshCatalog();
        await open(id);
      }
    } finally {
      busy = false;
      const selected = catalog.find(entry => entry.id === selector.value);
      withdrawButton.disabled = !singer.value || !current || current.revision !== selected?.revisions;
    }
  });
  return { open, setCatalog };
}
