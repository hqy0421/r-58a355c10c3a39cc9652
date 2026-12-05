import { api } from "./api.mjs";
import { button, element, node, range, seconds, status, table } from "./elements.mjs";

const fitNames = { home: "Home voice", cover: "Approved cover", out_of_range: "Outside range", unapproved_voice: "Voice not approved" };

function singerRow(singer) {
  return [singer.name, singer.home, singer.covers?.join(", ") || "—", range(singer.range),
    singer.moves?.length ? singer.moves.map(rule => rule.from + " → " + rule.to + " " + seconds(rule.seconds)).join(", ") :
      seconds(singer.switch_seconds)];
}

export function setupProgram(program, showChair) {
  element("program-count").textContent = program.songs.length + " songs · " + program.singers.length + " singers";
  const filter = element("singer-filter");
  const list = element("singer-list");
  function writeSingers() {
    const query = filter.value.toLocaleLowerCase().trim();
    const found = program.singers.filter(singer => [singer.name, singer.id, singer.home, ...singer.covers ?? []]
      .some(value => value.toLocaleLowerCase().includes(query)));
    list.replaceChildren(found.length
      ? table(["Singer", "Home", "Covers", "MIDI range", "Change rule"], found.map(singerRow))
      : node("p", "No singers match this search.", { class: "note" }));
  }
  filter.addEventListener("input", writeSingers);
  writeSingers();
  element("song-list").replaceChildren(...program.songs.map((song, index) => {
    const section = node("article", null, { class: "panel song" });
    const title = node("div", null, { class: "section-title" });
    title.append(node("h3", (index + 1) + ". " + song.title), node("span", seconds(song.gap_before_seconds) + " before", { class: "badge" }));
    section.append(title, table(["Chair", "Voice", "MIDI range", "Roster"], song.chairs.map(chair =>
      [chair.id, chair.voice, range(chair.range), button("Check candidates", () => showChair(song.id, chair.id))])));
    return section;
  }));
}

function candidateCells(candidate) {
  const fit = candidate.blocked ? "Withdrawn · " + fitNames[candidate.fit] : fitNames[candidate.fit];
  const misses = [candidate.low_miss ? "Low " + candidate.low_miss : "", candidate.high_miss ? "High " + candidate.high_miss : ""]
    .filter(Boolean).join(" · ");
  return [candidate.name, candidate.home, range(candidate.range), fit, misses || "—", candidate.assigned || "—"];
}

export function setupEligibility() {
  const modal = element("candidate-dialog");
  const notice = element("candidate-notice");
  const output = element("candidate-table");
  let sequence = 0;
  element("close-candidates").addEventListener("click", () => modal.close());
  modal.addEventListener("close", () => sequence++);
  return async (song, chair, id, revision) => {
    const ticket = ++sequence;
    output.replaceChildren();
    status(notice, "Reading the singer roster…");
    if (!modal.open) modal.showModal();
    try {
      const record = await api.candidates(song, chair, id, revision);
      if (ticket !== sequence) return;
      element("candidate-title").textContent = record.title + " · " + record.chair_id;
      status(notice, record.home_count + " in home voice, " + record.cover_count + " approved covers, " +
        record.unavailable_count + " withdrawn. MIDI shortfall is shown in semitones.");
      const rows = record.candidates.map(candidateCells);
      output.replaceChildren(table(["Singer", "Home", "Range", "Eligibility", "Shortfall", "Current chair"], rows));
    } catch (error) {
      if (ticket === sequence) status(notice, error.message, true);
    }
  };
}
