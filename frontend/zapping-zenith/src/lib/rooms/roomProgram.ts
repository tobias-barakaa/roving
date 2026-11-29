// frontend: src/lib/rooms/roomProgram.ts
/**
 * The study program (focus / break timer) at the top of a room.
 * The SERVER owns the timer. This file draws what it says, counts down locally between
 * polls, and sends the host's actions. Everyone in the room sees the same clock.
 */

export interface Program {
  totalRounds: number;
  focusSeconds: number;
  breakSeconds: number;
  currentRound: number;
  currentPhase: "focus" | "break";
  status: "draft" | "running" | "paused" | "completed" | "cancelled";
  phaseEndsAt?: string;
  pausedRemainingMs?: number;
}
export interface ProgramView { program: Program | null; canControl: boolean; serverTime: string }

export interface ProgramOptions {
  groupId: string;
  roomId: string;
  announce?(text: string): void;
}
export interface ProgramHandle { destroy(): void }

const PRESETS = [
  { key: "25", label: "25 min", sub: "5 min break", focus: 25, brk: 5, rounds: 5 },
  { key: "30", label: "30 min", sub: "5 min break", focus: 30, brk: 5, rounds: 5 },
  { key: "50", label: "50 min", sub: "10 min break", focus: 50, brk: 10, rounds: 5 },
  { key: "70", label: "70 min", sub: "10 min break", focus: 70, brk: 10, rounds: 4 },
  { key: "120", label: "2 hours", sub: "15 min break", focus: 120, brk: 15, rounds: 2 },
] as const;
const DEFAULT_PRESET = "50";

function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls = "", text?: string) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

const pad = (n: number) => String(n).padStart(2, "0");
function clockText(ms: number) {
  const s = Math.max(0, Math.ceil(ms / 1000));
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60);
  return h ? `${h}:${pad(m)}:${pad(s % 60)}` : `${pad(m)}:${pad(s % 60)}`;
}
function spanText(minutes: number) {
  const h = Math.floor(minutes / 60), m = minutes % 60;
  return [h ? `${h}h` : "", m || !h ? `${m}m` : ""].filter(Boolean).join(" ");
}

export function initRoomProgram(host: HTMLElement, before: Element | null, opts: ProgramOptions): ProgramHandle {
  // PUBLIC_API_URL may be written as "http://host:8080", ".../api" or ".../api/v1".
  const base = ((import.meta.env.PUBLIC_API_URL as string | undefined) || "http://localhost:8080")
    .replace(/\/+$/, "").replace(/\/api(\/v1)?$/, "");
  const api = `${base}/api/v1`;
  const url = `${api}/groups/${encodeURIComponent(opts.groupId)}/rooms/${encodeURIComponent(opts.roomId)}/program`;

  // Any older, static program strip in the page would be a second, dead timer.
  host.querySelectorAll<HTMLElement>(".rm-program").forEach((n) => (n.hidden = true));

  const card = el("section", "rm-program");
  card.setAttribute("aria-label", "Study program");
  const body = el("div", "rm-program__body");
  const message = el("p", "rm-program__message"); message.setAttribute("role", "status"); message.hidden = true;
  card.append(body, message);
  host.insertBefore(card, before);

  let view: ProgramView | null = null;
  let offset = 0;          // server time minus local time
  let latest = 0;          // serverTime of the newest answer applied
  let shownKey = "";
  let busy = false;
  let destroyed = false;
  let lastDueFetch = 0;
  let messageTimer: number | undefined;
  let timeEl: HTMLElement | null = null;
  let barEl: HTMLElement | null = null;
  let dialog: HTMLDialogElement | null = null;

  function say(text: string) {
    window.clearTimeout(messageTimer);
    message.textContent = text;
    message.hidden = false;
    messageTimer = window.setTimeout(() => (message.hidden = true), 6000);
  }

  async function request(method: string, path = "", payload?: unknown): Promise<void> {
    const res = await fetch(url + path, {
      method,
      credentials: "include",
      headers: payload ? { "Content-Type": "application/json" } : undefined,
      body: payload ? JSON.stringify(payload) : undefined,
    });
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new Error((data as { error?: string } | null)?.error ?? `Request failed (${res.status}) for ${method} ${url}${path}`);
    apply(data as ProgramView);
  }

  const refresh = () => request("GET").catch((e: Error) => {
    if (!view && !destroyed) body.replaceChildren(el("p", "rm-program__hint", `Couldn't load the study program: ${e.message} · ${url}`));
  });

  /** Runs one host action; buttons are locked until it finishes. */
  async function act(fn: () => Promise<void>) {
    if (busy) return;
    busy = true;
    card.setAttribute("aria-busy", "true");
    try { await fn(); }
    catch (e) { say((e as Error).message); await refresh(); }
    finally { busy = false; card.removeAttribute("aria-busy"); }
  }

  function apply(next: ProgramView) {
    const stamp = Date.parse(next.serverTime);
    if (destroyed || stamp < latest) return; // a slow, older answer
    latest = stamp;
    offset = stamp - Date.now();
    const old = view?.program;
    view = next;
    const p = next.program;
    if (old && p && old.status === "running") {
      if (p.status === "completed") notify("Study program complete. Well done.");
      else if (p.status === "running" && (p.currentPhase !== old.currentPhase || p.currentRound !== old.currentRound)) {
        notify(p.currentPhase === "break" ? "Focus finished. Time for a break." : `Break over. Focus round ${p.currentRound} begins.`);
      }
    }
    render();
  }

  function notify(text: string) {
    say(text);
    opts.announce?.(text);
    try { // a short chime; browsers may refuse before the first click, which is fine
      const ctx = new AudioContext();
      const osc = ctx.createOscillator(), gain = ctx.createGain();
      osc.frequency.value = 660;
      gain.gain.setValueAtTime(0.12, ctx.currentTime);
      gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.8);
      osc.connect(gain).connect(ctx.destination);
      osc.start(); osc.stop(ctx.currentTime + 0.8);
      osc.onended = () => void ctx.close();
    } catch { /* no sound */ }
  }

  function confirmThen(title: string, text: string, yes: string, run: () => void) {
    dialog?.remove();
    const d = el("dialog", "rm-dialog");
    const row = el("div", "rm-dialog__actions");
    const no = el("button", "btn btn--ghost btn--sm", "Keep going"); no.type = "button";
    const ok = el("button", "btn btn--primary btn--sm", yes); ok.type = "button";
    no.addEventListener("click", () => d.close());
    ok.addEventListener("click", () => { d.close(); run(); });
    d.addEventListener("close", () => d.remove());
    row.append(no, ok);
    d.append(el("h2", "", title), el("p", "", text), row);
    document.body.append(d);
    dialog = d;
    d.showModal();
  }

  function button(label: string, onClick: () => void, kind = "btn--ghost") {
    const b = el("button", `btn btn--sm ${kind}`, label); b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }

  /* ---------------------------------------------------------------- drawing */

  function render() {
    if (!view) return;
    const p = view.program;
    const key = JSON.stringify([view.canControl, p?.status, p?.currentRound, p?.currentPhase, p?.totalRounds, p?.focusSeconds, p?.breakSeconds]);
    if (key !== shownKey) { // rebuild only on change, so a half-filled form survives polling
      shownKey = key;
      timeEl = barEl = null;
      body.replaceChildren();
      card.dataset.status = p?.status ?? "none";
      card.dataset.phase = p?.currentPhase ?? "focus";
      if (p && (p.status === "running" || p.status === "paused")) drawTimer(p);
      else if (view.canControl) drawSetup(p);
      else drawWaiting(p);
    }
    tick();
  }

  function drawTimer(p: Program) {
    const paused = p.status === "paused";
    const onBreak = p.currentPhase === "break";
    const info = el("div", "rm-program__info");
    info.append(el("p", "rm-program__phase", `${paused ? "Paused · " : ""}${onBreak ? "Break" : "Focus"}`),
      el("p", "rm-program__hint", `Round ${p.currentRound} of ${p.totalRounds}`));
    timeEl = el("div", "rm-clock rm-program__time"); timeEl.setAttribute("role", "timer");

    const dots = el("ol", "rm-program__rounds");
    dots.setAttribute("aria-hidden", "true");
    for (let i = 1; i <= p.totalRounds; i++) {
      const li = el("li");
      li.dataset.state = i < p.currentRound || (i === p.currentRound && onBreak) ? "done" : i === p.currentRound ? "now" : "todo";
      dots.append(li);
    }

    const row = el("div", "rm-program__actions");
    if (view!.canControl) {
      row.append(
        button(paused ? "Resume" : "Pause", () => void act(() => request("POST", paused ? "/resume" : "/pause")), "btn--primary"),
        button(onBreak ? "Skip break" : "Skip focus", () => void act(() => request("POST", "/skip", { round: p.currentRound, phase: p.currentPhase }))),
        button("Reset", () => confirmThen("Reset the program?", "It goes back to round 1 and waits for you to start it again.", "Reset", () => void act(() => request("POST", "/reset")))),
        button("Cancel program", () => confirmThen("Cancel the program?", "The timer stops for everyone in the room.", "Cancel program", () => void act(() => request("POST", "/cancel")))),
      );
    }
    const bar = el("div", "rm-program__progress");
    barEl = el("span"); bar.append(barEl);
    body.append(info, timeEl, dots, row, bar);
  }

  function drawWaiting(p: Program | null) {
    const title = !p ? "No study program yet" : p.status === "completed" ? "Program complete" : p.status === "cancelled" ? "Program cancelled" : "Waiting to start";
    const text = p?.status === "draft"
      ? `${p.totalRounds} × ${spanText(p.focusSeconds / 60)} focus with ${spanText(p.breakSeconds / 60)} breaks. The host starts it.`
      : "The room host can set one up and start it.";
    const info = el("div", "rm-program__info");
    info.append(el("p", "rm-program__phase", title), el("p", "rm-program__hint", text));
    body.append(info);
  }

  function drawSetup(p: Program | null) {
    const saved = p ? { focus: p.focusSeconds / 60, brk: p.breakSeconds / 60, rounds: p.totalRounds } : null;
    const match = saved && PRESETS.find((x) => x.focus === saved.focus && x.brk === saved.brk);
    const selected = saved ? match?.key ?? "custom" : DEFAULT_PRESET;
    const base = PRESETS.find((x) => x.key === DEFAULT_PRESET)!;

    const form = el("form", "rm-program__setup");
    const title = p?.status === "completed" ? "Program complete. Start another?" : p?.status === "cancelled" ? "Program cancelled. Start again?" : "Plan your study program";

    const choices = el("fieldset", "rm-program__choices");
    choices.append(el("legend", "visually-hidden", "Focus length"));
    for (const o of [...PRESETS, { key: "custom", label: "Custom", sub: "Your times" }]) {
      const label = el("label", "rm-program__choice");
      const input = el("input"); input.type = "radio"; input.name = "preset"; input.value = o.key; input.checked = o.key === selected;
      const text = el("span"); text.append(el("strong", "", o.label), el("small", "", o.sub));
      label.append(input, text);
      choices.append(label);
    }

    const number = (name: string, text: string, value: number, min: number, max: number) => {
      const wrap = el("label", "rm-program__field");
      const input = el("input", "input"); input.type = "number"; input.name = name;
      input.min = String(min); input.max = String(max); input.step = "1"; input.required = true; input.value = String(value);
      wrap.append(el("span", "", text), input);
      return { wrap, input };
    };
    const focus = number("focus", "Focus (minutes)", saved?.focus ?? base.focus, 1, 240);
    const brk = number("break", "Break (minutes)", saved?.brk ?? base.brk, 0, 60);
    const rounds = number("rounds", "Focus rounds", saved?.rounds ?? base.rounds, 1, 20);
    const fields = el("div", "rm-program__fields");
    fields.append(focus.wrap, brk.wrap, rounds.wrap);

    const summary = el("p", "rm-program__hint");
    const sync = () => {
      const custom = form.querySelector<HTMLInputElement>('input[name="preset"]:checked')?.value === "custom";
      focus.wrap.hidden = brk.wrap.hidden = !custom;
      const f = Number(focus.input.value), b = Number(brk.input.value), r = Number(rounds.input.value);
      const breaks = b > 0 ? Math.max(0, r - 1) : 0;
      summary.textContent = f > 0 && r > 0 ? `${r} focus ${r === 1 ? "round" : "rounds"}, ${breaks} ${breaks === 1 ? "break" : "breaks"} · ${spanText(r * f + breaks * b)} in total` : "";
    };
    choices.addEventListener("change", () => {
      const key = form.querySelector<HTMLInputElement>('input[name="preset"]:checked')?.value;
      const preset = PRESETS.find((x) => x.key === key);
      if (preset) { focus.input.value = String(preset.focus); brk.input.value = String(preset.brk); rounds.input.value = String(preset.rounds); }
      sync();
    });
    fields.addEventListener("input", sync);

    const go = el("button", "btn btn--primary", "Start program"); go.type = "submit";
    form.addEventListener("submit", (e) => {
      e.preventDefault();
      void act(async () => {
        await request("PUT", "", {
          totalRounds: Number(rounds.input.value),
          focusSeconds: Number(focus.input.value) * 60,
          breakSeconds: Number(brk.input.value) * 60,
        });
        await request("POST", "/start");
      });
    });

    const foot = el("div", "rm-program__foot");
    foot.append(summary, go);
    form.append(el("p", "rm-program__phase", title), choices, fields, foot);
    body.append(form);
    sync();
  }

  function tick() {
    const p = view?.program;
    if (!p || !timeEl) return;
    const length = (p.currentPhase === "break" ? p.breakSeconds : p.focusSeconds) * 1000;
    const left = p.status === "paused" ? p.pausedRemainingMs ?? 0 : p.phaseEndsAt ? Date.parse(p.phaseEndsAt) - (Date.now() + offset) : 0;
    timeEl.textContent = clockText(left);
    if (barEl) barEl.style.transform = `scaleX(${Math.min(1, Math.max(0, 1 - left / length)).toFixed(4)})`;
    // The phase ended: ask the server what comes next (at most once a second).
    if (p.status === "running" && left <= 0 && Date.now() - lastDueFetch > 1000) {
      lastDueFetch = Date.now();
      void refresh();
    }
  }

  const ticker = window.setInterval(tick, 250);
  const poller = window.setInterval(() => { if (!document.hidden && !busy) void refresh(); }, 3000);
  body.append(el("p", "rm-program__hint", "Loading the study program…"));
  void refresh();

  return {
    destroy() {
      destroyed = true;
      window.clearInterval(ticker);
      window.clearInterval(poller);
      window.clearTimeout(messageTimer);
      dialog?.remove();
      card.remove();
    },
  };
}
