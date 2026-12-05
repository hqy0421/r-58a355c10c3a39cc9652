import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import net from 'node:net';

async function until(predicate, description) {
  for (let attempt = 0; attempt < 100; attempt++) {
    if (await predicate()) return;
    await delay(70);
  }
  throw new Error('Timed out: ' + description);
}

async function connect(child) {
  let info = '';
  let failure;
  child.stderr.on('data', chunk => { info += chunk; });
  child.once('error', error => { failure = error; });
  await until(() => {
    if (failure) throw failure;
    return info.includes('DevTools listening on ws://127.0.0.1:');
  }, 'local browser started');
  const port = /DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)/.exec(info)[1];
  const tabs = await (await fetch('http://127.0.0.1:' + port + '/json/list')).json();
  const socket = new WebSocket(tabs.find(item => item.type === 'page').webSocketDebuggerUrl);
  await once(socket, 'open');
  let sequence = 0;
  const pending = new Map();
  socket.addEventListener('message', event => {
    const result = JSON.parse(event.data);
    if (pending.has(result.id)) pending.get(result.id)(result);
  });
  async function send(method, params = {}) {
    const id = ++sequence;
    let timer;
    const reply = await new Promise((resolve, reject) => {
      timer = setTimeout(() => reject(new Error('Browser request timed out: ' + method)), 8_000);
      pending.set(id, resolve);
      socket.send(JSON.stringify({ id, method, params }));
    }).finally(() => {
      clearTimeout(timer);
      pending.delete(id);
    });
    if (reply.error) throw new Error(reply.error.message);
    return reply.result;
  }
  return {
    close: () => socket.close(), send,
    async evaluate(action) {
      const outcome = await send('Runtime.evaluate', {
        expression: '(' + action.toString() + ')()', returnByValue: true, awaitPromise: true,
      });
      if (outcome.exceptionDetails) throw new Error(outcome.exceptionDetails.exception?.description ?? outcome.exceptionDetails.text);
      return outcome.result.value;
    },
  };
}

const temporary = await mkdtemp(join(tmpdir(), "choircarry-browser-"));
const probe = net.createServer();
probe.listen(0, "127.0.0.1");
await once(probe, "listening");
const address = "127.0.0.1:" + probe.address().port;
await new Promise((resolve, reject) => probe.close(error => error ? reject(error) : resolve()));
const origin = "http://" + address;
assert.ok(process.env.CHOIRCARRY_BIN, "Set CHOIRCARRY_BIN to the server executable");
const app = spawn(process.env.CHOIRCARRY_BIN,
  ["-addr", address, "-program", "examples/evening.json", "-stage", "examples/evening-stage.json",
    "-ledger", join(temporary, "plans.json")], { stdio: "ignore" });
const stoppedApp = new Promise(resolve => app.once("close", resolve));
const browser = spawn(process.env.CHROMIUM_BIN ?? "chromium", [
  "--headless", "--disable-gpu", "--remote-debugging-port=0", "--remote-debugging-address=127.0.0.1",
  "--user-data-dir=" + join(temporary, "profile"), "about:blank",
], { stdio: ["ignore", "ignore", "pipe"] });
const stoppedBrowser = new Promise(resolve => browser.once("close", resolve));
let page;
try {
  await until(async () => {
    try { return (await fetch(origin + "/program")).ok; } catch { return false; }
  }, "Go server is up");
  page = await connect(browser);
  const evaluate = page.evaluate;
  await page.send("Emulation.setDeviceMetricsOverride", { width: 1200, height: 850, mobile: false, deviceScaleFactor: 1 });
  await page.send("Page.navigate", { url: origin + "/studio/" });
  await until(() => evaluate(() => document.querySelector("#song-list button")), "loaded program");
  await evaluate(() => document.querySelector("#song-list button").click());
  await until(() => evaluate(() => document.querySelector("#candidate-table").textContent.includes("Outside range")), "real eligibility dialog");
  await evaluate(() => {
    document.querySelector("#close-candidates").click();
    document.querySelector("[data-view=casting]").click();
    document.querySelector("#preview").click();
  });
  await until(() => evaluate(() => document.querySelector("#cast-result").textContent.includes("Proposed lineup")),
    "preview the planner's output");
  assert.deepEqual(await (await fetch(origin + "/plans")).json(), []);
  await evaluate(() => document.querySelector("#publish").click());
  await until(() => evaluate(() => document.querySelector("#stage-result").textContent.includes("19:32:27")), "published stage book");
  await until(() => evaluate(() => !document.querySelector("#crew-note button").disabled), "crew notes available");
  await evaluate(() => {
    const form = document.querySelector("#crew-note");
    form.elements.message.value = "Keep one copy at the door";
    form.requestSubmit();
  });
  await until(() => evaluate(() => document.querySelector("#crew-notes").textContent.includes("Keep one copy")), "note saved");
  await evaluate(() => document.querySelector("#crew-notes button").click());
  await until(() => evaluate(() => document.querySelector("#crew-notes").textContent.includes("Reopen")), "note marked done");
  await evaluate(() => {
    const form = document.querySelector("#withdraw");
    window.confirm = () => true;
    form.elements.singer.value = "vera";
    form.requestSubmit();
  });
  await until(() => evaluate(() => document.querySelector("#comparison").textContent.includes("newly empty") &&
    document.querySelector("#stage-result").textContent.includes("Open chair")), "actual withdrawal and comparison");
  await until(() => evaluate(() => document.querySelector("#crew-notes").textContent.includes("No crew notes")), "edition isolation");
  await evaluate(() => {
    const select = document.querySelector("#revision-select");
    select.value = "0";
    select.dispatchEvent(new Event("change"));
  });
  await until(() => evaluate(() => document.querySelector("#crew-notes").textContent.includes("Keep one copy") &&
    document.querySelector("#stage-result").textContent.includes("Vera")), "original casting and note still readable");
  const href = await evaluate(() => document.querySelector("#cue-export").href);
  const downloaded = await (await fetch(href)).text();
  assert.match(downloaded, /19:32:27/);
  process.stdout.write("ChoirCarry · eligibility, preview, publication, edition comparison, crew notes and CSV passed.\n");
} finally {
  page?.close();
  browser.kill();
  app.kill();
  await Promise.all([stoppedApp, stoppedBrowser]);
  await rm(temporary, { recursive: true, force: true, maxRetries: 8 });
}

