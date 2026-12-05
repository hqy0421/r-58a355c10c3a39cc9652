export const element = id => document.getElementById(id);

export function node(tag, text, attrs = {}) {
  const item = document.createElement(tag);
  if (text !== undefined && text !== null) item.textContent = String(text);
  for (const [key, value] of Object.entries(attrs)) item.setAttribute(key, value);
  return item;
}

export function button(text, callback, className = "") {
  const item = node("button", text, { type: "button", class: className });
  item.addEventListener("click", callback);
  return item;
}

export function table(columnNames, rows) {
  const content = node("div", null, { class: "table-wrap" });
  const grid = node("table");
  content.append(grid);
  const title = grid.createTHead().insertRow();
  for (const heading of columnNames) title.append(node("th", heading, { scope: "col" }));
  const body = grid.createTBody();
  for (const cells of rows) {
    const line = body.insertRow();
    for (const cell of cells) {
      const value = line.insertCell();
      if (cell instanceof Node) value.append(cell);
      else value.textContent = cell ?? "—";
    }
  }
  return content;
}

export function choices(select, options, selected = "") {
  select.replaceChildren(...options.map(([value, text]) => new Option(text, value, false, String(value) === String(selected))));
  select.disabled = !options.length;
}

export function status(target, message, failed = false) {
  target.textContent = message;
  target.dataset.kind = failed ? "error" : "ok";
}

export function detail(heading, content) {
  const item = node("details");
  item.append(node("summary", heading), content);
  return item;
}

export function seconds(time) {
  return time + " s";
}

export function edition(revision) {
  return revision === 0 ? "First publication" : "Revision " + revision;
}

export function singerName(program, id) {
  if (!id) return "Open chair";
  return program.singers.find(singer => singer.id === id)?.name ?? id;
}

export function range(value) {
  return value.low + "–" + value.high;
}

export function scoreStrip(score) {
  const lane = node("dl", undefined, { class: "score-strip" });
  const measures = { gaps: "Open chairs", changed_seats: "Changed chairs", voice_switches: "Voice changes", covers: "Cover placements" };
  for (const [key, name] of Object.entries(measures)) {
    const measure = node("div");
    measure.append(node("dt", name), node("dd", score[key]));
    lane.append(measure);
  }
  return lane;
}
