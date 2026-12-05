export class ServiceError extends Error {
  constructor(status, message) {
    super(message);
    this.name = "ServiceError";
    this.status = status;
  }
}

async function json(endpoint, options) {
  const response = await fetch(endpoint, { ...options, headers: { Accept: "application/json", ...options?.headers } });
  if (!response.ok) {
    let message = response.statusText;
    try {
      const payload = await response.json();
      if (typeof payload.error === "string") message = payload.error;
    } catch {
      message ||= "The concert service did not return a response.";
    }
    throw new ServiceError(response.status, message || "Unable to read the concert service.");
  }
  return response.json();
}

function form(endpoint, data, method = "POST") {
  return json(endpoint, { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(data) });
}

const planRoute = id => "/plans/" + encodeURIComponent(id);

function revisionQuery(revision, other = {}) {
  const parameters = new URLSearchParams({ revision, ...other });
  return "?" + parameters.toString();
}

export const api = {
  program: () => json("/program"),
  plans: () => json("/plans"),
  preview: pins => form("/plans/preview", { pins }),
  publish: pins => form("/plans", { pins }),
  plan: id => json(planRoute(id)),
  runbook: (id, revision) => json(planRoute(id) + "/runbook" + revisionQuery(revision)),
  compare: (id, revision, against) => json(planRoute(id) + "/compare" + revisionQuery(revision, { against })),
  candidates(song, chair, id, revision) {
    const prefix = id ? planRoute(id) : "/program";
    const suffix = "/songs/" + encodeURIComponent(song) + "/chairs/" + encodeURIComponent(chair);
    return json(prefix + suffix + (id ? revisionQuery(revision) : ""));
  },
  withdraw: (id, singer) => form(planRoute(id) + "/withdrawals", { singer_id: singer }),
  casting: (id, revision, song) => planRoute(id) + "/casting.csv" + revisionQuery(revision, song ? { song } : {}),
  cues: (id, revision) => planRoute(id) + "/cues.csv" + revisionQuery(revision),
  notes: (id, revision) => json(planRoute(id) + "/notes" + revisionQuery(revision)),
  addNote: (id, revision, data) => form(planRoute(id) + "/notes" + revisionQuery(revision), data),
  markNote: (id, revision, noteId, done) => form(planRoute(id) + "/notes/" + noteId + revisionQuery(revision), { done }, "PATCH"),
  deleteNote: (id, revision, noteId) => json(planRoute(id) + "/notes/" + noteId + revisionQuery(revision), { method: "DELETE" }),
};
