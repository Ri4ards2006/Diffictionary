const $ = (id) => document.getElementById(id);
const NAMES = { en: "Englisch", de: "Deutsch" };
const ADJECTIVE = { en: "Englisches", de: "Deutsches" };
const CHECK = "M8 27 L19 39 L41 9";
const WRONG = "M31 8 C22 4 20 12 20 20 L18 44 M10 23 L32 21"; // the red "f" for Fehler
const WHEEL = [0, 32, 15, 19, 4, 21, 2, 25, 17, 34, 6, 27, 13, 36, 11, 30, 8, 23, 10, 5, 24, 16, 33, 1, 20, 14, 31, 9, 22, 18, 29, 7, 28, 12, 35, 3, 26];
const RED = new Set([1, 3, 5, 7, 9, 12, 14, 16, 18, 19, 21, 23, 25, 27, 30, 32, 34, 36]);
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");

let from = "en", to = "de";
let round = null;
let turns = 0;

// Without a server (GitHub Pages) the same API runs as WebAssembly in this page.
const engine = document.documentElement.dataset.engine === "wasm" ? import("./engine.js") : null;

async function send(method, path, body) {
  if (engine) return (await engine).send(method, path, body);
  return fetch(path, { method, body, headers: body && { "Content-Type": "application/json" } });
}

async function api(path, body) {
  let res;
  try {
    res = await (body === undefined ? send("GET", "api/" + path) : send("POST", "api/" + path, JSON.stringify(body)));
  } catch {
    throw { error: engine ? "Das Wörterbuch konnte nicht geladen werden. Lade die Seite neu."
      : "Keine Verbindung zum Server. Prüf dein Netz und versuch es noch einmal." };
  }
  const data = await res.json().catch(() => ({ error: "Der Server hat etwas Unlesbares geantwortet." }));
  if (!res.ok) throw data;
  return data;
}

// One request at a time: a second click must not start a second action.
let busy = false;
async function act(button, work, onError) {
  if (busy) return;
  busy = true;
  button.disabled = true;
  try {
    await work();
  } catch (err) {
    if (!err.error) throw err;
    onError(err);
  } finally {
    busy = false;
    button.disabled = false;
  }
}

/* ---------- Header ---------- */

function showDebt(euros) {
  $("debt").textContent = euros + " €";
  const strokes = Math.min(euros / 20, 15); // more would not fit on the mat
  let d = "", x = 2;
  for (let i = 1; i <= strokes; i++) {
    if (i % 5) { d += `M${x} 2 V20 `; x += 6; }
    else { d += `M${x - 28} 17 L${x - 1} 5 `; x += 7; }
  }
  $("tally").innerHTML = `<path d="${d}" fill="none"/>`;
  $("tally").setAttribute("width", strokes ? x : 0);
}

function setDirection(a, b) {
  [from, to] = [a, b];
  $("from").textContent = from.toUpperCase();
  $("to").textContent = to.toUpperCase();
  $("swap").setAttribute("aria-label", `Richtung tauschen, jetzt ${NAMES[from]} nach ${NAMES[to]}`);
  $("word").placeholder = ADJECTIVE[from] + " Wort";
}

/* ---------- Asking for a word ---------- */

function askError(err) {
  const box = $("ask-error");
  box.textContent = err.error;
  if (err.suggestions?.length) {
    box.append(" Meintest du:");
    for (const word of err.suggestions) {
      const b = document.createElement("button");
      b.type = "button";
      b.textContent = word;
      b.onclick = () => ask(word);
      box.append(b);
    }
  }
  box.hidden = false;
}

function ask(word) {
  $("word").value = word;
  $("ask-error").hidden = true;
  act($("go"), async () => {
    show(await api("rounds", { text: word, from, to }));
    $("word").blur(); // closes the phone keyboard so the problem is visible
    $("sheet-word").focus({ preventScroll: true });
    $("sheet").scrollIntoView({ block: "start", behavior: reducedMotion.matches ? "auto" : "smooth" });
  }, askError);
}

/* ---------- The sheet ---------- */

function show(r) {
  round = r;
  showDebt(r.debt);
  $("intro").hidden = true;
  $("sheet").hidden = false;
  $("sheet-word").textContent = r.text;
  $("ruler").setAttribute("aria-label", `Banalität ${r.banality} von 100`);
  requestAnimationFrame(() => { $("marker").style.left = r.banality + "%"; });
  $("name").textContent = r.name;
  $("task").textContent = r.ask;
  // Formulas are MathML that the server builds from its own syntax tree.
  $("statement").innerHTML = r.statement.map((row) => `<div>${row.join("")}</div>`).join("");

  const open = r.state === "open";
  $("answer-form").hidden = !open;
  if (open) {
    $("answer").value = "";
    $("answer").placeholder = "z. B. " + r.hint;
    $("reading").textContent = "";
    showKeys(r.vars ?? []);
  }
  $("verdict").hidden = open;
  $("toll").hidden = r.state !== "failed";
  $("toll-error").hidden = true;
  $("wheel").hidden = r.state !== "failed" && !r.spin; // on the table as soon as it is the way out
  $("result").hidden = r.state !== "done";
  if (!open) showVerdict(r);
  if (r.state === "done") showResult(r);
}

function showVerdict(r) {
  $("mark").firstElementChild.setAttribute("d", r.correct ? CHECK : WRONG);
  $("verdict-text").classList.toggle("ok", r.correct);
  $("verdict-text").textContent = r.correct ? "Richtig." : r.gaveUp ? "Aufgegeben. Richtig wäre gewesen:" : "Falsch. Richtig wäre gewesen:";
  $("solution").innerHTML = r.correct ? "" : r.solution;
  $("solution").hidden = r.correct;
}

function showResult(r) {
  $("outcome").textContent = r.correct ? "Ehrlich verdient:"
    : !r.spin ? "20 € stehen auf dem Deckel. Bitte sehr:"
    : r.spin.won ? `${pocket(r.spin)}. Gewonnen, das geht aufs Haus:`
    : `${pocket(r.spin)}. Verloren, 40 € auf den Deckel:`;
  const [first, ...rest] = r.translations;
  $("translation").textContent = first;
  $("translation").lang = r.to;
  $("others").textContent = rest.length ? "Auch: " + rest.join(", ") : "";
}

const pocket = (spin) => spin.color === "green" ? "Null" : `${spin.number} ${spin.color === "red" ? "Rot" : "Schwarz"}`;

function showKeys(vars) {
  const fn = vars.length ? ["e^(", "sin(", "cos(", ...(vars.includes("y") ? ["sinh("] : [])] : ["e^", "pi"];
  $("keys").replaceChildren(...[...vars, "^", "(", ")", "/", ...fn].map((text) => {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = text;
    b.onpointerdown = (e) => e.preventDefault(); // keep the keyboard open
    b.onclick = () => {
      const input = $("answer");
      input.setRangeText(text, input.selectionStart, input.selectionEnd, "end");
      input.focus();
      input.dispatchEvent(new Event("input"));
    };
    return b;
  }));
}

/* ---------- Live preview: how the server reads the answer ---------- */

let previewTimer, previewSeq = 0;
function cancelPreview() { previewSeq++; clearTimeout(previewTimer); }
$("answer").oninput = () => {
  cancelPreview();
  const seq = previewSeq, input = $("answer").value;
  if (!input.trim()) { $("reading").textContent = ""; return; }
  previewTimer = setTimeout(async () => {
    let html = "", text = "";
    try {
      html = (await api(`rounds/${round.id}/preview`, { answer: input })).math;
    } catch (err) {
      text = err.error;
    }
    if (seq !== previewSeq) return; // a newer keystroke won
    $("reading").textContent = text || "Ich lese: ";
    if (html) $("reading").insertAdjacentHTML("beforeend", html);
  }, 200);
};

/* ---------- Actions ---------- */

$("ask").onsubmit = (e) => { e.preventDefault(); ask($("word").value); };
$("swap").onclick = () => setDirection(to, from);
for (const b of document.querySelectorAll("[data-word]")) b.onclick = () => { setDirection("en", "de"); ask(b.dataset.word); };

const answerError = (err) => { $("reading").textContent = err.error; $("answer").focus(); };
const tollError = (err) => { $("toll-error").textContent = err.error; $("toll-error").hidden = false; };

function settle(r) {
  show(r);
  (r.state === "done" ? $("translation") : $("verdict-text")).focus({ preventScroll: true });
  const [target, block] = r.state === "done" ? [$("result"), "nearest"] : [$("verdict"), "start"];
  target.scrollIntoView({ block, behavior: reducedMotion.matches ? "auto" : "smooth" });
}

$("answer-form").onsubmit = (e) => {
  e.preventDefault();
  cancelPreview();
  act($("submit"), async () => settle(await api(`rounds/${round.id}/answer`, { answer: $("answer").value })), answerError);
};
$("give-up").onclick = () => {
  cancelPreview();
  act($("give-up"), async () => settle(await api(`rounds/${round.id}/give-up`, {})), answerError);
};
$("pay").onclick = () => act($("pay"), async () => settle(await api(`rounds/${round.id}/pay`, {})), tollError);
for (const b of document.querySelectorAll("[data-bet]")) {
  b.onclick = () => act(b, async () => {
    const r = await api(`rounds/${round.id}/roulette`, { color: b.dataset.bet });
    $("toll").hidden = true;
    $("wheel").scrollIntoView({ block: "center", behavior: "smooth" });
    await spinTo(r.spin.number);
    settle(r);
  }, tollError);
}
$("again").onclick = () => { $("word").value = ""; scrollTo({ top: 0 }); $("word").focus(); };

/* ---------- Wheel ---------- */

function drawWheel() {
  const step = 360 / WHEEL.length, half = (step / 2) * Math.PI / 180;
  const p = (r, a) => `${(r * Math.sin(a)).toFixed(2)} ${(-r * Math.cos(a)).toFixed(2)}`;
  $("pockets").innerHTML = WHEEL.map((n, i) => `<g transform="rotate(${(i * step).toFixed(3)})">
    <path class="${n === 0 ? "green" : RED.has(n) ? "red" : "black"}" d="M${p(54, -half)} L${p(92, -half)} A92 92 0 0 1 ${p(92, half)} L${p(54, half)} A54 54 0 0 0 ${p(54, -half)}Z"/>
    <text y="-79">${n}</text></g>`).join("") + '<circle r="54"/>';
}

function rotateTo(n) {
  $("pockets").style.transform = `rotate(${turns * 360 - WHEEL.indexOf(n) * 360 / WHEEL.length}deg)`;
}

async function spinTo(n) {
  $("pockets").getBoundingClientRect(); // apply the start position before animating
  turns += 5;
  rotateTo(n);
  await new Promise((done) => setTimeout(done, reducedMotion.matches ? 300 : 4300));
}

/* ---------- Start ---------- */

drawWheel();
showDebt(0);
if (engine) {
  $("loading").hidden = false;
  engine.then((e) => e.ready).finally(() => { $("loading").hidden = true; }).catch(() => {}); // api reports it
}
api("me").then((me) => {
  showDebt(me.debt);
  if (me.round) {
    setDirection(me.round.from, me.round.to);
    $("word").value = me.round.text;
    if (me.round.spin) rotateTo(me.round.spin.number);
    show(me.round);
  }
}).catch(askError);
if ("serviceWorker" in navigator) navigator.serviceWorker.register("sw.js").catch(() => {});
