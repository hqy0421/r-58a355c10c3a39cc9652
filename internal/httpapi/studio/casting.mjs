import { api } from "./api.mjs";
import { button, choices, element, node, scoreStrip, seconds, singerName, status, table } from "./elements.mjs";

function findSong(program, id) {
  return program.songs.find(song => song.id === id);
}

function fit(singer, chair) {
  return singer.range.low <= chair.range.low && singer.range.high >= chair.range.high &&
    (singer.home === chair.voice || singer.covers?.includes(chair.voice));
}

function previewPanel(program, preview, showChair) {
  const result = node("article", null, { class: "panel" });
  result.append(node("h3", "Proposed lineup"), scoreStrip(preview.score));
  for (const lineup of preview.lineups) {
    const song = findSong(program, lineup.song_id);
    result.append(node("h4", song.title), table(["Chair", "Voice", "Singer", "Eligibility"], lineup.placements.map(role =>
      [role.chair_id, role.voice, singerName(program, role.singer_id),
        button("Check candidates", () => showChair(song.id, role.chair_id))])));
  }
  if (preview.gaps.length) {
    const why = {
      no_eligible_singer: "No eligible singer",
      all_eligible_singers_assigned: "Eligible singers already assigned",
      adjacent_transition_conflict: "Adjacent voice change is too short",
      unfilled: "Unfilled in the proposed lineup",
    };
    result.append(node("h4", "Open chairs"), table(["Song", "Chair", "Eligible", "Reason"],
      preview.gaps.map(gap => [findSong(program, gap.song_id).title, gap.chair_id, gap.eligible, why[gap.reason] ?? gap.reason])));
  }
  if (preview.transitions.length) {
    result.append(node("h4", "Voice changes"), table(["Singer", "At song", "Voice", "Needed", "Available"],
      preview.transitions.map(change => [singerName(program, change.singer_id),
        findSong(program, change.to_song).title, change.from_voice + " → " + change.to_voice,
        seconds(change.required_seconds), seconds(change.available_seconds)])));
  }
  return result;
}

export function setupCasting(program, showChair, openPlan, onPlans) {
  const pins = [];
  const form = element("pin-form");
  const fields = form.elements;
  const notice = element("pin-status");
  const pinList = element("pin-list");
  const proposed = element("cast-result");
  const preview = element("preview");
  const publish = element("publish");
  const pinSubmit = form.querySelector("button[type=submit]");
  const publishedList = element("published-list");
  let doing = false;
  let refreshID = 0;
  function drawSlots() {
    const song = findSong(program, fields.song.value);
    choices(fields.chair, song.chairs.map(chair => [chair.id, chair.id + " · " + chair.voice]), fields.chair.value);
    drawCandidates();
  }
  function drawCandidates() {
    const song = findSong(program, fields.song.value);
    const chair = song.chairs.find(item => item.id === fields.chair.value);
    const eligible = program.singers.filter(singer => fit(singer, chair));
    choices(fields.singer, eligible.map(singer => [singer.id, singer.name]), fields.singer.value);
    pinSubmit.disabled = doing || !eligible.length;
  }
  function drawPins() {
    pinList.replaceChildren();
    if (!pins.length) {
      pinList.append(node("p", "No requests. The planner will fill all eligible chairs it can.", { class: "note" }));
      return;
    }
    pinList.append(table(["Song", "Chair", "Singer", ""], pins.map((pin, index) => [
      findSong(program, pin.song_id).title, pin.chair_id, singerName(program, pin.singer_id),
      button("Remove", () => {
        if (doing) return;
        pins.splice(index, 1);
        proposed.replaceChildren();
        drawPins();
        status(notice, "Removed the casting request.");
      }),
    ])));
  }
  form.addEventListener("submit", event => {
    event.preventDefault();
    if (doing) return;
    const next = { song_id: fields.song.value, chair_id: fields.chair.value, singer_id: fields.singer.value };
    if (!next.singer_id) return;
    if (pins.some(pin => pin.song_id === next.song_id && pin.chair_id === next.chair_id)) {
      status(notice, "Remove the existing request for this chair first.", true);
      return;
    }
    if (pins.some(pin => pin.song_id === next.song_id && pin.singer_id === next.singer_id)) {
      status(notice, "This singer already has a request in the same song.", true);
      return;
    }
    pins.push(next);
    proposed.replaceChildren();
    drawPins();
    status(notice, "Added " + singerName(program, next.singer_id) + " to the requests.");
  });
  async function run(write) {
    if (doing) return;
    doing = true;
    preview.disabled = publish.disabled = pinSubmit.disabled = true;
    status(notice, write ? "Publishing the lineup…" : "Checking the proposed lineup…");
    try {
      if (write) {
        const saved = await api.publish(pins);
        proposed.replaceChildren(previewPanel(program, saved.issued, showChair));
        status(notice, "Published " + saved.id + ".");
        await refresh();
        openPlan(saved.id);
      } else {
        const draft = await api.preview(pins);
        proposed.replaceChildren(previewPanel(program, draft, showChair));
        status(notice, "Preview available.");
      }
    } catch (error) {
      status(notice, error.message, true);
    } finally {
      doing = false;
      preview.disabled = publish.disabled = false;
      drawCandidates();
    }
  }
  async function refresh() {
    const ticket = ++refreshID;
    try {
      const records = await api.plans();
      if (ticket !== refreshID) return;
      onPlans(records);
      publishedList.replaceChildren(...records.map(entry => {
        const record = node("article", null, { class: "published-entry" });
        record.append(button(entry.id, () => openPlan(entry.id)), node("p",
          entry.revisions + " revisions · " + entry.score.gaps + " open chairs", { class: "note" }));
        return record;
      }));
      if (!records.length) publishedList.append(node("p", "No plans have been published.", { class: "note" }));
    } catch (error) {
      if (ticket === refreshID) publishedList.replaceChildren(node("p", error.message, { class: "error" }));
    }
  }
  choices(fields.song, program.songs.map(song => [song.id, song.title]));
  fields.song.addEventListener("change", drawSlots);
  fields.chair.addEventListener("change", drawCandidates);
  element("refresh").addEventListener("click", refresh);
  preview.addEventListener("click", () => run(false));
  publish.addEventListener("click", () => run(true));
  drawSlots();
  drawPins();
  return { refresh };
}
