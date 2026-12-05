import { api } from "./api.mjs";
import { element, status } from "./elements.mjs";
import { setupEligibility, setupProgram } from "./program.mjs";
import { setupCasting } from "./casting.mjs";
import { setupStage } from "./runbook.mjs";

const links = [...document.querySelectorAll("[data-view]")];
function showPage(view) {
  for (const link of links) {
    const open = link.dataset.view === view;
    link.setAttribute("aria-pressed", String(open));
    element(link.dataset.view).hidden = !open;
  }
}

async function start() {
  const notice = element("global-status");
  status(notice, "Opening concert program…");
  try {
    const program = await api.program();
    element("concert").textContent = program.title;
    document.title = program.title + " · ChoirCarry";
    const showChair = setupEligibility();
    let casting;
    const stage = setupStage(program, showChair, () => casting.refresh());
    function openPlan(id) {
      showPage("runbook");
      stage.open(id);
    }
    casting = setupCasting(program, showChair, openPlan, stage.setCatalog);
    setupProgram(program, showChair);
    links.forEach(link => link.addEventListener("click", () => showPage(link.dataset.view)));
    await casting.refresh();
    status(notice, "");
  } catch (error) {
    status(notice, error.message, true);
  }
}

start();
