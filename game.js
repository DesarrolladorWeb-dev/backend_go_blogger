// ⚠️ Cambia esta URL por la de tu servicio en Render (sin barra final)
const API_URL = "https://TU-SERVICIO.onrender.com";

const KEYS = ["qwertyuiop", "asdfghjklñ", "⏎zxcvbnm⌫"];
const $ = (s) => document.querySelector(s);
const store = {
  get: (k, d) => { try { return JSON.parse(localStorage.getItem(k)) ?? d; } catch { return d; } },
  set: (k, v) => { try { localStorage.setItem(k, JSON.stringify(v)); } catch {} },
};

let day, state, current = "", busy = false;
const playerId = (() => {
  let id = store.get("pp_player");
  if (!id) { id = (crypto.randomUUID ? crypto.randomUUID() : String(Math.random()).slice(2) + Date.now()); store.set("pp_player", id); }
  return id;
})();

function msg(t) { $("#pp-msg").textContent = t || ""; }

async function api(path, opts) {
  const r = await fetch(API_URL + path, opts);
  const data = await r.json();
  if (!r.ok) throw new Error(data.error || "Error");
  return data;
}

function buildBoard() {
  const b = $("#pp-board"); b.innerHTML = "";
  for (let r = 0; r < 6; r++) {
    const row = document.createElement("div"); row.className = "row";
    for (let c = 0; c < 5; c++) { const t = document.createElement("div"); t.className = "tile"; row.appendChild(t); }
    b.appendChild(row);
  }
  const kb = $("#pp-kb"); kb.innerHTML = "";
  KEYS.forEach((line) => {
    const row = document.createElement("div"); row.className = "krow";
    [...line].forEach((k) => {
      const btn = document.createElement("button");
      btn.className = "key" + (k === "⏎" || k === "⌫" ? " wide" : "");
      btn.textContent = k; btn.dataset.k = k;
      btn.onclick = () => press(k);
      row.appendChild(btn);
    });
    kb.appendChild(row);
  });
}

function paintRow(i, word, result) {
  const tiles = $("#pp-board").children[i].children;
  [...word].forEach((ch, c) => {
    tiles[c].textContent = ch;
    tiles[c].className = "tile filled" + (result ? " " + result[c] : "");
    if (result) colorKey(ch, result[c]);
  });
}

function colorKey(ch, s) {
  const k = document.querySelector(`.key[data-k="${ch}"]`);
  if (!k) return;
  const rank = { absent: 1, present: 2, correct: 3 };
  const cur = ["correct", "present", "absent"].find((x) => k.classList.contains(x));
  if (!cur || rank[s] > rank[cur]) { k.classList.remove("correct", "present", "absent"); k.classList.add(s); }
}

function paintCurrent() {
  const row = $("#pp-board").children[state.guesses.length];
  if (!row) return;
  [...row.children].forEach((t, i) => { t.textContent = current[i] || ""; t.className = "tile" + (current[i] ? " filled" : ""); });
}

async function press(k) {
  if (busy || state.done) return;
  if (k === "⌫" || k === "Backspace") current = current.slice(0, -1);
  else if (k === "⏎" || k === "Enter") return submit();
  else if (/^[a-zñ]$/i.test(k) && current.length < 5) current += k.toLowerCase();
  paintCurrent();
}

async function submit() {
  if (current.length < 5) return msg("Faltan letras");
  busy = true; msg("");
  try {
    const attempt = state.guesses.length + 1;
    const res = await api("/api/guess", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ guess: current, attempt }),
    });
    state.guesses.push({ word: current, result: res.result });
    paintRow(attempt - 1, current, res.result);
    current = "";
    if (res.solved || attempt === 6) {
      state.done = true; state.solved = res.solved;
      msg(res.solved ? "¡Bien hecho! 🎉" : "La palabra era: " + (res.answer || "").toUpperCase());
      updateStats(res.solved);
      finish(true);
    }
    store.set("pp_state", state);
  } catch (e) { msg(e.message); }
  busy = false;
}

function updateStats(solved) {
  const s = store.get("pp_stats", { streak: 0, last: 0, played: 0, won: 0 });
  s.played++; if (solved) s.won++;
  s.streak = solved ? (s.last === day - 1 ? s.streak + 1 : 1) : 0;
  s.last = day; store.set("pp_stats", s);
}

async function finish(send) {
  $("#pp-end").hidden = false;
  $("#pp-nick").value = store.get("pp_nick", "");
  if (send && !state.sent) {
    try {
      await api("/api/result", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ player_id: playerId, nickname: $("#pp-nick").value, attempts: state.guesses.length, solved: !!state.solved }),
      });
      state.sent = true; store.set("pp_state", state);
    } catch {}
  }
  loadLeaderboard();
}

async function loadLeaderboard() {
  try {
    const list = await api("/api/leaderboard");
    $("#pp-lb").innerHTML = list.map((x) => `<li>${x.nickname.replace(/[<>&]/g, "")} — ${x.attempts}/6</li>`).join("") || "<li>Sé el primero 🏆</li>";
  } catch {}
}

function share() {
  const em = { correct: "🟩", present: "🟨", absent: "⬛" };
  const grid = state.guesses.map((g) => g.result.map((r) => em[r]).join("")).join("\n");
  const s = store.get("pp_stats", { streak: 0 });
  const text = `🇵🇪 Palabra Peruana #${day} ${state.solved ? state.guesses.length : "X"}/6 🔥${s.streak}\n${grid}\n${location.href}`;
  if (navigator.share) navigator.share({ text }).catch(() => {});
  else navigator.clipboard.writeText(text).then(() => msg("¡Copiado! Pégalo donde quieras"));
}

async function init() {
  buildBoard();
  msg("Cargando… (el servidor puede tardar unos segundos en despertar)");
  try {
    day = (await api("/api/daily")).day;
  } catch { return msg("No se pudo conectar. Recarga la página."); }
  msg(""); $("#pp-day").textContent = "Reto #" + day;
  state = store.get("pp_state", null);
  if (!state || state.day !== day) state = { day, guesses: [], done: false };
  state.guesses.forEach((g, i) => paintRow(i, g.word, g.result));
  if (state.done) { msg(state.solved ? "¡Ya resolviste el de hoy! 🎉" : "Ya jugaste hoy. ¡Vuelve mañana!"); finish(!state.sent); }
  document.addEventListener("keydown", (e) => { if (!e.ctrlKey && !e.metaKey && !e.altKey) press(e.key); });
  $("#pp-share").onclick = share;
  $("#pp-nick").onchange = (e) => store.set("pp_nick", e.target.value);
}
init();
