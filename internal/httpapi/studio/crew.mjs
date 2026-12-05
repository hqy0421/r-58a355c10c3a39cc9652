import { api } from "./api.mjs";
import { button, choices, element, node, status, table } from "./elements.mjs";

const desks = { front: "Front of house", backstage: "Backstage", accompanist: "Accompanist" };

export function crewNotes() {
  const panel = element("crew-panel");
  const form = element("crew-note");
  const output = element("crew-notes");
  const notice = element("crew-status");
  const submit = form.querySelector("button");
  let current;
  let sequence = 0;
  let busy = false;

  function setBusy(active) {
    busy = active;
    submit.disabled = active;
    output.querySelectorAll("button").forEach(item => { item.disabled = active; });
  }

  function draw(records) {
    if (!records.length) {
      output.replaceChildren(node("p", "No crew notes for this edition.", { class: "note" }));
      return;
    }
    output.replaceChildren(table(["Song", "Desk", "Note", "Status", "Actions"], records.map(row => {
      const song = current.songs.find(item => item.id === row.song_id);
      const actions = node("div", null, { class: "buttons" });
      actions.append(
        button(row.done ? "Reopen" : "Mark done",
          () => operate((plan, revision) => api.markNote(plan, revision, row.id, !row.done), "Updated the crew note.")),
        button("Remove", () => {
          if (window.confirm("Remove this crew note?")) {
            operate((plan, revision) => api.deleteNote(plan, revision, row.id), "Removed the crew note.");
          }
        })
      );
      return [song?.title ?? "Entire program", desks[row.desk], row.message, row.done ? "Done" : "Open", actions];
    })));
  }

  async function operate(operation, message, saved) {
    if (!current || busy) return;
    const ticket = ++sequence;
    const { plan_id, revision } = current;
    setBusy(true);
    try {
      const records = await operation(plan_id, revision);
      if (ticket !== sequence) return;
      draw(records);
      status(notice, message);
      saved?.();
    } catch (err) {
      if (ticket === sequence) status(notice, err.message, true);
    } finally {
      if (ticket === sequence) setBusy(false);
    }
  }

  form.addEventListener("submit", event => {
    event.preventDefault();
    const data = new FormData(form);
    operate(async (plan, revision) => {
      await api.addNote(plan, revision, { song_id: data.get("song"), desk: data.get("desk"), message: data.get("message") });
      return api.notes(plan, revision);
    }, "Saved the crew note.", () => { form.elements.message.value = ""; });
  });

  function close() {
    ++sequence;
    current = undefined;
    panel.hidden = true;
    setBusy(false);
  }

  async function open(runbook) {
    close();
    current = runbook;
    const ticket = ++sequence;
    choices(form.elements.song, [["", "Entire program"], ...runbook.songs.map(row => [row.id, row.title])]);
    form.elements.message.value = "";
    output.replaceChildren();
    status(notice, "Reading stage notes…");
    panel.hidden = false;
    setBusy(true);
    try {
      const records = await api.notes(current.plan_id, current.revision);
      if (ticket !== sequence) return;
      draw(records);
      status(notice, "");
    } catch (err) {
      if (ticket !== sequence) return;
      status(notice, err.message, true);
    } finally {
      if (ticket === sequence) setBusy(false);
    }
  }
  return { open, close };
}
