// frontend/src/lib/chess/chessGame.ts
// One game: board (chessground), clocks, moves, actions. The SERVER is the referee:
// we only draw what it says and propose moves; if it disagrees the board snaps back.
import { Chessground } from "chessground";
import type { Api } from "chessground/api";
import type { Key } from "chessground/types";
import "chessground/assets/chessground.base.css";
import "chessground/assets/chessground.brown.css";
import "chessground/assets/chessground.cburnett.css";
import "../../styles/chess.css";

import { chessApi, type ChessState, type Color } from "../api/chess";
import { ApiError, describeError } from "../api/client";
import { createDialogs } from "./chessDialog";
import { openChessSocket, type ChessEvent, type ChessSocket } from "./chessSocket";

export interface GameHandle { destroy(): void }
export interface GameOptions {
  groupId: string;
  gameId: string;
  meUserId: string;
  onExit(reason?: string): void;
  announce?(text: string): void;
}

const METHOD: Record<string, string> = {
  checkmate: "checkmate", resignation: "resignation", flag: "timeout", draw_agreement: "agreement",
  stalemate: "stalemate", threefold_repetition: "repetition", fivefold_repetition: "repetition",
  fifty_move: "the fifty-move rule", seventy_five_move: "the 75-move rule", insufficient_material: "insufficient material",
};

function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls = "", text?: string) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

function fmtClock(ms: number): string {
  if (ms < 10_000) return `0:${(ms / 1000).toFixed(1).padStart(4, "0")}`;
  const s = Math.floor(ms / 1000);
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60;
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${String(sec).padStart(2, "0")}` : `${m}:${String(sec).padStart(2, "0")}`;
}

export function openGame(container: HTMLElement, opts: GameOptions): GameHandle {
  const { groupId, gameId, meUserId } = opts;
  let state: ChessState | null = null;
  let cg: Api | null = null;
  let offset = 0;                 // server time minus local time
  let busy = false;
  let timeoutTriedAt = 0;          // throttles timeout claims
  let expirySent = false;
  let identityMismatch = false;    // the server sees a different account than this page does
  let opponentOnline: boolean | null = null;
  let destroyed = false;
  let boardKey = "";               // what the board currently shows; redraw only when it changes
  let castleAlias = new Map<string, Key>(); // "e1h1" (king onto rook) -> "g1"
  let lowTimeWarned = false;
  let gone = false;                // the game no longer exists on the server
  const dialogs = createDialogs();

  /* ---------- DOM ---------- */
  container.replaceChildren();
  const root = el("div", "ch-game");
  const boardCol = el("div", "ch-game__board");
  const topBar = el("div", "ch-player");
  const boardEl = el("div", "ch-board");
  const bottomBar = el("div", "ch-player");
  const promo = el("div", "ch-promo"); promo.hidden = true;
  const toastEl = el("p", "ch-toast"); toastEl.setAttribute("role", "status"); toastEl.hidden = true;
  boardCol.append(topBar, boardEl, bottomBar, promo, toastEl);

  const side = el("div", "ch-game__side");
  const statusEl = el("p", "ch-status"); statusEl.setAttribute("role", "status");
  const errEl = el("p", "ch-error"); errEl.setAttribute("role", "alert"); errEl.hidden = true;
  const pendingEl = el("p", "ch-muted"); pendingEl.setAttribute("aria-hidden", "true"); // countdown: not announced every second
  const actions = el("div", "ch-actions");
  const movesEl = el("ol", "ch-moves"); movesEl.setAttribute("aria-label", "Moves");
  const back = el("button", "btn btn--ghost btn--sm", "← Back to lobby"); back.type = "button";
  back.addEventListener("click", () => opts.onExit());
  side.append(back, statusEl, pendingEl, errEl, actions, movesEl);
  root.append(boardCol, side);
  container.append(root);

  const topName = el("span", "ch-player__name"), topDot = el("span", "ch-dot"), topClock = el("span", "ch-clock");
  const botName = el("span", "ch-player__name"), botDot = el("span", "ch-dot"), botClock = el("span", "ch-clock");
  topDot.setAttribute("aria-hidden", "true"); botDot.setAttribute("aria-hidden", "true");
  topBar.append(topDot, topName, topClock);
  bottomBar.append(botDot, botName, botClock);

  /* ---------- helpers ---------- */
  const myColor = (): Color | null => {
    if (!state || identityMismatch) return null;
    if (state.white?.userId === meUserId) return "w";
    if (state.black?.userId === meUserId) return "b";
    return null;
  };
  const cgColor = (c: Color) => (c === "w" ? "white" : "black");
  const showError = (msg: string) => { errEl.textContent = msg; errEl.hidden = !msg; };
  let toastTimer: number | undefined;
  function toast(msg: string) {
    window.clearTimeout(toastTimer);
    toastEl.textContent = msg; toastEl.hidden = false;
    toastTimer = window.setTimeout(() => { toastEl.hidden = true; }, 5000);
  }

  function clockMs(c: Color): number | null {
    if (!state) return null;
    const base = c === "w" ? state.clock.whiteRemainingMs : state.clock.blackRemainingMs;
    if (base == null) return null;
    if (state.status === "active" && state.turnColor === c && state.clock.startedAt) {
      return Math.max(0, base - (Date.now() + offset - Date.parse(state.clock.startedAt)));
    }
    return base;
  }

  function resultText(s: ChessState): string {
    const how = METHOD[s.resultMethod ?? ""] ?? "";
    if (s.result === "1/2-1/2") return `Draw by ${how}`;
    const me = myColor();
    const whiteWon = s.result === "1-0";
    if (!me) return `${whiteWon ? "White" : "Black"} won by ${how}`;
    return `${whiteWon === (me === "w") ? "You won" : "You lost"} by ${how}`;
  }

  /* ---------- board ---------- */
  function applyBoard(s: ChessState, force = false) {
    const me = myColor();
    const live = !!me && s.status === "active";
    // Polls and socket reconnects often repeat the same position. Redrawing then would
    // undo a move that is still being sent, or drop the piece being dragged.
    const key = `${s.version}|${s.status}|${s.fen}|${me}`;
    if (cg && !force && key === boardKey) return;
    boardKey = key;
    promo.hidden = true;

    const dests = new Map<Key, Key[]>();
    castleAlias = new Map();
    if (live && s.turnColor === me && s.dests) {
      for (const [from, to] of Object.entries(s.dests)) dests.set(from as Key, [...to] as Key[]);
      // The server lists castling as the king moving two squares (e1g1). Also allow
      // the other common gesture: dropping the king on its own rook (e1h1).
      const rank = me === "w" ? "1" : "8";
      const kingSq = `e${rank}` as Key;
      const king = dests.get(kingSq);
      const isKing = fenPieceAt(s.fen, kingSq) === (me === "w" ? "K" : "k");
      if (king && isKing) {
        for (const [target, rook] of [["g", "h"], ["c", "a"]]) {
          const to = `${target}${rank}` as Key, alias = `${rook}${rank}` as Key;
          if (king.includes(to)) { king.push(alias); castleAlias.set(kingSq + alias, to); }
        }
      }
    }
    const config = {
      fen: s.fen,
      orientation: me ? cgColor(me) : "white",
      turnColor: cgColor(s.turnColor),
      check: s.check ? cgColor(s.check) : false,
      lastMove: (s.lastMove ?? undefined) as Key[] | undefined,
      movable: { free: false, color: live ? cgColor(me!) : undefined, dests, showDests: true, events: { after: onUserMove } },
      premovable: { enabled: false },
      draggable: { showGhost: true },
      highlight: { lastMove: true, check: true },
    };
    if (!cg) {
      // Never use viewOnly: chessground binds mouse/touch listeners only when the board is
      // created and cannot add them later. The game creator's board is created while the
      // game is still pending, so it stayed dead until a page reload. movable.color above
      // is what stops people moving when they should not.
      cg = Chessground(boardEl, { ...config, coordinates: true, animation: { enabled: true, duration: 180 } } as never);
    } else {
      cg.set(config as never);
    }
  }

  /** The piece letter on a square of a FEN, or "" when the square is empty. */
  function fenPieceAt(fen: string, square: string): string {
    const row = fen.split(" ")[0].split("/")[8 - Number(square[1])] ?? "";
    const file = square.charCodeAt(0) - 97;
    let x = 0;
    for (const ch of row) {
      if (ch >= "1" && ch <= "8") x += Number(ch);
      else { if (x === file) return ch; x++; }
      if (x > file) break;
    }
    return "";
  }

  function onUserMove(orig: Key, dest: Key) {
    if (!state || busy) { if (state) applyBoard(state, true); return; }
    const castleDest = castleAlias.get(orig + dest);
    if (castleDest) { void submit(orig, castleDest, ""); return; }
    const piece = cg?.state.pieces.get(dest);
    const isPromotion = piece?.role === "pawn" && (dest[1] === "8" || dest[1] === "1");
    if (isPromotion) askPromotion(orig, dest);
    else void submit(orig, dest, "");
  }

  function askPromotion(orig: Key, dest: Key) {
    promo.replaceChildren();
    promo.append(el("p", "ch-promo__title", "Promote to"));
    const row = el("div", "ch-promo__row");
    const pieces: [string, string, string][] = [["q", "♕", "Queen"], ["r", "♖", "Rook"], ["b", "♗", "Bishop"], ["n", "♘", "Knight"]];
    for (const [code, glyph, name] of pieces) {
      const b = el("button", "btn ch-promo__btn"); b.type = "button";
      b.setAttribute("aria-label", name);
      b.append(el("span", "ch-promo__glyph", glyph), el("span", "", name));
      b.addEventListener("click", () => { promo.hidden = true; void submit(orig, dest, code); });
      row.append(b);
    }
    const cancel = el("button", "btn btn--ghost btn--sm", "Cancel"); cancel.type = "button";
    cancel.addEventListener("click", () => { promo.hidden = true; if (state) applyBoard(state, true); });
    promo.append(row, cancel);
    promo.hidden = false;
    (row.firstElementChild as HTMLElement | null)?.focus();
  }

  async function submit(orig: string, dest: string, promotion: string) {
    if (!state) return;
    busy = true; showError("");
    try {
      const res = await chessApi.move(groupId, gameId, { orig, dest, promotion, version: state.version });
      applyState(res.state);
    } catch (err) {
      const why = describeError(err);
      showError(why);
      toast(`Move not accepted: ${why}`);
      boardKey = ""; // force a redraw so the piece returns to where the server has it
      await refresh();
      if (state) applyBoard(state);
    } finally { busy = false; }
  }

  /* ---------- rendering ---------- */
  function applyState(s: ChessState) {
    if (destroyed || s.id !== gameId) return;
    if (state && s.version < state.version) return; // an older snapshot arrived late
    const prev = state;
    const wasActive = prev?.status === "active";
    state = s;
    if (s.viewerId) identityMismatch = s.viewerId !== meUserId;
    if (s.serverTime) offset = Date.parse(s.serverTime) - Date.now();
    applyBoard(s);
    render();
    if (wasActive && s.status === "completed") {
      opts.announce?.(resultText(s));
      showResult(s);
    }
    syncDrawOffer(prev, s);
    if (prev?.status === "pending" && s.status === "active") toast("Your opponent has joined. The game is on.");
    ensureSocket();
  }

  /* ---------- pop-ups ---------- */
  function showResult(s: ChessState) {
    const me = myColor();
    const draw = s.result === "1/2-1/2";
    const won = !draw && !!me && (s.result === "1-0") === (me === "w");
    const flagged = s.resultMethod === "flag";
    const title = flagged ? "Time's up" : draw ? "Draw" : !me ? "Game over" : won ? "You won!" : "You lost";
    dialogs.open("result", {
      glyph: flagged ? "⌛" : draw ? "½" : won || !me ? "♔" : "♟",
      title,
      text: `${resultText(s)}.`,
      actions: [
        { label: "Review board" },
        { label: "Back to lobby", primary: true, run: () => opts.onExit() },
      ],
    });
  }

  function syncDrawOffer(prev: ChessState | null, s: ChessState) {
    const me = myColor();
    if (!me || s.status !== "active") { dialogs.close("draw"); return; }
    const incoming = !!s.drawOffer && s.drawOffer !== me;
    if (!incoming) dialogs.close("draw-offer");
    // Open once, when the offer first appears. Escape leaves the side buttons available.
    if (incoming && prev?.drawOffer !== s.drawOffer) {
      dialogs.open("draw-offer", {
        glyph: "½",
        title: "Draw offered",
        text: "Your opponent offers a draw.",
        actions: [
          { label: "Decline", run: () => void act(() => chessApi.declineDraw(groupId, gameId)) },
          { label: "Accept draw", primary: true, run: () => void act(() => chessApi.acceptDraw(groupId, gameId)) },
        ],
      });
    }
    // My offer vanished without a move being made: the opponent declined it.
    if (prev?.drawOffer === me && !s.drawOffer && prev.version === s.version) toast("Your draw offer was declined.");
  }

  function confirmThen(title: string, text: string, yes: string, run: () => void) {
    dialogs.open("draw-confirm", { glyph: "?", title, text, actions: [{ label: "Keep playing" }, { label: yes, primary: true, run }] });
  }

  async function act(fn: () => Promise<unknown>) {
    showError("");
    try {
      const r = await fn();
      if (r && typeof r === "object" && "id" in r) applyState(r as ChessState);
    } catch (err) { showError(describeError(err)); await refresh(); }
  }

  function expired() {
    if (gone || destroyed) return;
    gone = true;
    if (state?.status !== "pending") { opts.onExit("That game is no longer available."); return; }
    const leave = () => opts.onExit("Nobody joined in time, so the game was closed.");
    dialogs.open("expired", {
      glyph: "⌛",
      title: "Nobody joined",
      text: "The game waited 3 minutes and has been closed. You can start a new one.",
      actions: [{ label: "Back to lobby", primary: true, run: leave }],
      onDismiss: leave,
    });
  }

  async function refresh() {
    if (gone) return;
    try { applyState(await chessApi.get(groupId, gameId)); }
    catch (err) {
      // The game is gone (an unjoined game expires after 3 minutes): back to the lobby.
      if (err instanceof ApiError && err.status === 404 && !destroyed) { expired(); return; }
      showError(describeError(err));
    }
  }

  function render() {
    const s = state;
    if (!s) return;
    const me = myColor();
    const bottom: Color = me ?? "w";
    const top: Color = bottom === "w" ? "b" : "w";
    const nameOf = (c: Color) => (c === "w" ? s.white : s.black)?.displayName ?? "Waiting for opponent…";

    topName.textContent = nameOf(top);
    botName.textContent = me ? `${nameOf(bottom)} (you)` : nameOf(bottom);
    const timed = s.clock.initialSeconds > 0;
    topClock.hidden = botClock.hidden = !timed;
    // Online dot: the opponent sits at the top; show it only once the socket has told us something.
    topDot.hidden = botDot.hidden = true;
    if (me && opponentOnline !== null) {
      topDot.hidden = false;
      topDot.dataset.online = String(opponentOnline);
      topDot.title = opponentOnline ? "Online" : "Offline";
    }
    tickClocks();

    // status
    if (identityMismatch) statusEl.textContent = "You are signed in as a different account in another tab or window. Reload this page to continue.";
    else if (s.status === "pending") statusEl.textContent = "Waiting for an opponent to join…";
    else if (s.status === "completed") statusEl.textContent = resultText(s);
    else if (!me) statusEl.textContent = `You are not a player in this game, so you can watch but not move. ${s.turnColor === "w" ? "White" : "Black"} to move.`;
    else if (s.drawOffer && s.drawOffer !== me) statusEl.textContent = "Your opponent offers a draw";
    else if (s.drawOffer === me) statusEl.textContent = "Draw offered. Waiting for a reply";
    else statusEl.textContent = s.turnColor === me ? "Your move" : "Opponent's move";
    statusEl.dataset.tone = s.status === "completed" ? "done" : s.status === "active" && s.turnColor === me ? "mine" : "";

    // actions
    actions.replaceChildren();
    const btn = (label: string, onClick: () => void, cls = "btn btn--ghost btn--sm") => {
      const b = el("button", cls, label); b.type = "button";
      b.addEventListener("click", onClick);
      actions.append(b);
    };
    if (s.status === "pending" && me) { // only the creator is seated while pending
      btn("Cancel game", () => confirmThen("Cancel this game?", "It will be removed from the lobby.", "Cancel game",
        () => void act(async () => { await chessApi.cancel(groupId, gameId); opts.onExit(); })));
    }
    if (s.status === "active" && me) {
      if (s.drawOffer && s.drawOffer !== me) {
        btn("Accept draw", () => void act(() => chessApi.acceptDraw(groupId, gameId)), "btn btn--primary btn--sm");
        btn("Decline", () => void act(() => chessApi.declineDraw(groupId, gameId)));
      } else if (!s.drawOffer) {
        btn("Offer draw", () => confirmThen("Offer a draw?", "Your opponent can accept or decline. Making a move withdraws the offer.", "Offer draw",
          () => void act(() => chessApi.offerDraw(groupId, gameId))));
      }
      btn("Resign", () => confirmThen("Resign this game?", "Your opponent will win.", "Resign",
        () => void act(() => chessApi.resign(groupId, gameId))));
    }
    if (s.status === "completed") btn("Back to lobby", () => opts.onExit(), "btn btn--primary btn--sm");

    // moves: "1. e4 e5"
    movesEl.replaceChildren();
    for (let i = 0; i < s.moves.length; i += 2) {
      const li = el("li", "ch-moves__row");
      li.append(el("span", "ch-moves__n", `${s.moves[i].moveNumber}.`), el("span", "", s.moves[i].san), el("span", "", s.moves[i + 1]?.san ?? ""));
      movesEl.append(li);
    }
    movesEl.scrollTop = movesEl.scrollHeight;
  }

  function tickClocks() {
    const s = state;
    if (s && s.status === "pending" && s.expiresAt) {
      const left = Date.parse(s.expiresAt) - (Date.now() + offset);
      const sec = Math.max(0, Math.ceil(left / 1000));
      pendingEl.textContent = `This game expires in ${Math.floor(sec / 60)}:${String(sec % 60).padStart(2, "0")} if nobody joins.`;
      if (left <= 0 && !expirySent) { expirySent = true; void refresh(); }
    } else pendingEl.textContent = "";
    if (!s || s.clock.initialSeconds <= 0) return;
    const me = myColor();
    const bottom: Color = me ?? "w";
    const top: Color = bottom === "w" ? "b" : "w";
    const paint = (node: HTMLElement, c: Color) => {
      const ms = clockMs(c);
      node.textContent = ms == null ? "" : fmtClock(ms);
      node.classList.toggle("is-running", s.status === "active" && s.turnColor === c);
      node.classList.toggle("is-low", ms != null && ms < 20_000 && s.status === "active");
    };
    paint(topClock, top);
    paint(botClock, bottom);

    const mine = me && s.status === "active" ? clockMs(me) : null;
    if (!lowTimeWarned && mine !== null && mine > 0 && mine <= 30_000) {
      lowTimeWarned = true;
      toast("⌛ Less than 30 seconds left on your clock.");
    }

    // The side to move ran out. Nobody is moving, so ask the server to end the game (once).
    if (s.status === "active" && me && Date.now() - timeoutTriedAt > 3000) {
      const ms = clockMs(s.turnColor);
      if (ms !== null && ms <= 0) {
        timeoutTriedAt = Date.now(); // never more than one claim per 3 s, even if the server says "not yet"
        void chessApi.timeout(groupId, gameId).then(applyState).catch(() => { void refresh(); });
      }
    }
  }
  const clockTimer = window.setInterval(tickClocks, 100);

  /* ---------- realtime ---------- */
  const onEvent = (e: ChessEvent) => {
    if (e.state) applyState(e.state);
    switch (e.type) {
      case "opponent.connected": if (e.userId !== meUserId) { opponentOnline = true; render(); } break;
      case "opponent.disconnected": if (e.userId !== meUserId) { opponentOnline = false; render(); } break;
      case "draw.offer":
      case "draw.decline": if (!e.state) void refresh(); break; // older servers send no state
    }
  };
  // The socket is a speed-up, not a requirement: only players may open it, and if it is down
  // (or refused) the game keeps working by polling the server every few seconds.
  let socket: ChessSocket | null = null;
  let pollTimer: number | undefined;
  const setPolling = (on: boolean) => {
    window.clearInterval(pollTimer);
    pollTimer = undefined;
    if (on) pollTimer = window.setInterval(() => { if (!document.hidden && state?.status !== "completed" && !busy) void refresh(); }, 3000);
  };
  function ensureSocket() {
    if (socket || destroyed || !myColor()) return;
    setPolling(true); // until the socket proves itself
    socket = openChessSocket(groupId, gameId, onEvent, (open) => {
      setPolling(!open);
      if (open) void refresh();
    });
  }
  void refresh();

  return {
    destroy() {
      destroyed = true;
      window.clearInterval(clockTimer);
      socket?.close();
      window.clearInterval(pollTimer);
      window.clearTimeout(toastTimer);
      dialogs.close();
      cg?.destroy();
      container.replaceChildren();
    },
  };
}

// // frontend/src/lib/chess/chessGame.ts
// // One game: board (chessground), clocks, moves, actions. The SERVER is the referee:
// // we only draw what it says and propose moves; if it disagrees the board snaps back.
// import { Chessground } from "chessground";
// import type { Api } from "chessground/api";
// import type { Key } from "chessground/types";
// import "chessground/assets/chessground.base.css";
// import "chessground/assets/chessground.brown.css";
// import "chessground/assets/chessground.cburnett.css";
// import "../../styles/chess.css";

// import { chessApi, type ChessState, type Color } from "../api/chess";
// import { describeError } from "../api/client";
// import { openChessSocket, type ChessEvent, type ChessSocket } from "./chessSocket";

// export interface GameHandle { destroy(): void }
// export interface GameOptions {
//   groupId: string;
//   gameId: string;
//   meUserId: string;
//   onExit(): void;
//   announce?(text: string): void;
// }

// const METHOD: Record<string, string> = {
//   checkmate: "checkmate", resignation: "resignation", flag: "timeout", draw_agreement: "agreement",
//   stalemate: "stalemate", threefold_repetition: "repetition", fivefold_repetition: "repetition",
//   fifty_move: "the fifty-move rule", seventy_five_move: "the 75-move rule", insufficient_material: "insufficient material",
// };

// function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls = "", text?: string) {
//   const e = document.createElement(tag);
//   if (cls) e.className = cls;
//   if (text !== undefined) e.textContent = text;
//   return e;
// }

// function fmtClock(ms: number): string {
//   if (ms < 10_000) return `0:${(ms / 1000).toFixed(1).padStart(4, "0")}`;
//   const s = Math.floor(ms / 1000);
//   const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60;
//   return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${String(sec).padStart(2, "0")}` : `${m}:${String(sec).padStart(2, "0")}`;
// }

// export function openGame(container: HTMLElement, opts: GameOptions): GameHandle {
//   const { groupId, gameId, meUserId } = opts;
//   let state: ChessState | null = null;
//   let cg: Api | null = null;
//   let offset = 0;                 // server time minus local time
//   let busy = false;
//   let timeoutSent = false;
//   let opponentOnline: boolean | null = null;
//   let destroyed = false;
//   let resizeObs: ResizeObserver | null = null;

//   /* ---------- DOM ---------- */
//   container.replaceChildren();
//   const root = el("div", "ch-game");
//   const boardCol = el("div", "ch-game__board");
//   const topBar = el("div", "ch-player");
//   const boardEl = el("div", "ch-board");
//   const bottomBar = el("div", "ch-player");
//   const promo = el("div", "ch-promo"); promo.hidden = true;
//   boardCol.append(topBar, boardEl, bottomBar, promo);

//   const side = el("div", "ch-game__side");
//   const statusEl = el("p", "ch-status"); statusEl.setAttribute("role", "status");
//   const errEl = el("p", "ch-error"); errEl.setAttribute("role", "alert"); errEl.hidden = true;
//   const actions = el("div", "ch-actions");
//   const movesEl = el("ol", "ch-moves"); movesEl.setAttribute("aria-label", "Moves");
//   const back = el("button", "btn btn--ghost btn--sm", "← Back to lobby"); back.type = "button";
//   back.addEventListener("click", () => opts.onExit());
//   side.append(back, statusEl, errEl, actions, movesEl);
//   root.append(boardCol, side);
//   container.append(root);

//   const topName = el("span", "ch-player__name"), topDot = el("span", "ch-dot"), topClock = el("span", "ch-clock");
//   const botName = el("span", "ch-player__name"), botDot = el("span", "ch-dot"), botClock = el("span", "ch-clock");
//   topDot.setAttribute("aria-hidden", "true"); botDot.setAttribute("aria-hidden", "true");
//   topBar.append(topDot, topName, topClock);
//   bottomBar.append(botDot, botName, botClock);

//   /* ---------- helpers ---------- */
//   const myColor = (): Color | null => {
//     if (!state) return null;
//     if (state.white?.userId === meUserId) return "w";
//     if (state.black?.userId === meUserId) return "b";
//     return null;
//   };
//   const cgColor = (c: Color) => (c === "w" ? "white" : "black");
//   const showError = (msg: string) => { errEl.textContent = msg; errEl.hidden = !msg; };

//   function clockMs(c: Color): number | null {
//     if (!state) return null;
//     const base = c === "w" ? state.clock.whiteRemainingMs : state.clock.blackRemainingMs;
//     if (base == null) return null;
//     if (state.status === "active" && state.turnColor === c && state.clock.startedAt) {
//       return Math.max(0, base - (Date.now() + offset - Date.parse(state.clock.startedAt)));
//     }
//     return base;
//   }

//   function resultText(s: ChessState): string {
//     const how = METHOD[s.resultMethod ?? ""] ?? "";
//     if (s.result === "1/2-1/2") return `Draw by ${how}`;
//     const me = myColor();
//     const whiteWon = s.result === "1-0";
//     if (!me) return `${whiteWon ? "White" : "Black"} won by ${how}`;
//     return `${whiteWon === (me === "w") ? "You won" : "You lost"} by ${how}`;
//   }

//   /* ---------- board ---------- */
//   function applyBoard(s: ChessState) {
//     const me = myColor();
//     const myTurn = !!me && s.status === "active" && s.turnColor === me;
//     const dests = new Map<Key, Key[]>();
//     if (myTurn && s.dests) for (const [from, to] of Object.entries(s.dests)) dests.set(from as Key, to as Key[]);
//     const config = {
//       fen: s.fen,
//       turnColor: cgColor(s.turnColor) as "white" | "black",
//       check: s.check ? (cgColor(s.check) as "white" | "black") : false,
//       lastMove: (s.lastMove ?? undefined) as Key[] | undefined,
//       viewOnly: !me || s.status !== "active",
//       movable: { free: false, color: me && s.status === "active" ? cgColor(me) : undefined, dests, showDests: true, events: { after: onUserMove } },
//       premovable: { enabled: false },
//       draggable: { showGhost: true },
//       highlight: { lastMove: true, check: true },
//     } as const;
//     if (!cg) {
//       cg = Chessground(boardEl, { ...config, orientation: me ? cgColor(me) : "white", coordinates: true, animation: { enabled: true, duration: 180 } } as never);
//       // The board lives in a tab that can be hidden/resized: redraw whenever its box changes.
//       resizeObs = new ResizeObserver(() => cg?.redrawAll());
//       resizeObs.observe(boardEl);
//     } else {
//       cg.set({ ...config, orientation: me ? cgColor(me) : "white" } as never);
//     }
//   }

//   function onUserMove(orig: Key, dest: Key) {
//     if (!state || busy) { if (state) applyBoard(state); return; }
//     const piece = cg?.state.pieces.get(dest);
//     const isPromotion = piece?.role === "pawn" && (dest[1] === "8" || dest[1] === "1");
//     if (isPromotion) askPromotion(orig, dest);
//     else void submit(orig, dest, "");
//   }

//   function askPromotion(orig: Key, dest: Key) {
//     promo.replaceChildren();
//     promo.append(el("p", "ch-promo__title", "Promote to"));
//     const row = el("div", "ch-promo__row");
//     const pieces: [string, string, string][] = [["q", "♕", "Queen"], ["r", "♖", "Rook"], ["b", "♗", "Bishop"], ["n", "♘", "Knight"]];
//     for (const [code, glyph, name] of pieces) {
//       const b = el("button", "btn ch-promo__btn"); b.type = "button";
//       b.setAttribute("aria-label", name);
//       b.append(el("span", "ch-promo__glyph", glyph), el("span", "", name));
//       b.addEventListener("click", () => { promo.hidden = true; void submit(orig, dest, code); });
//       row.append(b);
//     }
//     const cancel = el("button", "btn btn--ghost btn--sm", "Cancel"); cancel.type = "button";
//     cancel.addEventListener("click", () => { promo.hidden = true; if (state) applyBoard(state); });
//     promo.append(row, cancel);
//     promo.hidden = false;
//     (row.firstElementChild as HTMLElement | null)?.focus();
//   }

//   async function submit(orig: string, dest: string, promotion: string) {
//     if (!state) return;
//     busy = true; showError("");
//     try {
//       const res = await chessApi.move(groupId, gameId, { orig, dest, promotion, version: state.version });
//       applyState(res.state);
//     } catch (err) {
//       showError(describeError(err));
//       await refresh(); // snap back to what the server says
//     } finally { busy = false; }
//   }

//   /* ---------- rendering ---------- */
//   function applyState(s: ChessState) {
//     if (destroyed || s.id !== gameId) return;
//     if (state && s.version < state.version) return; // an older snapshot arrived late
//     const wasActive = state?.status === "active";
//     state = s;
//     if (s.serverTime) offset = Date.parse(s.serverTime) - Date.now();
//     applyBoard(s);
//     render();
//     if (wasActive && s.status === "completed") opts.announce?.(resultText(s));
//     ensureSocket();
//   }

//   async function refresh() {
//     try { applyState(await chessApi.get(groupId, gameId)); }
//     catch (err) { showError(describeError(err)); }
//   }

//   function render() {
//     const s = state;
//     if (!s) return;
//     const me = myColor();
//     const bottom: Color = me ?? "w";
//     const top: Color = bottom === "w" ? "b" : "w";
//     const nameOf = (c: Color) => (c === "w" ? s.white : s.black)?.displayName ?? "Waiting for opponent…";

//     topName.textContent = nameOf(top);
//     botName.textContent = me ? `${nameOf(bottom)} (you)` : nameOf(bottom);
//     const timed = s.clock.initialSeconds > 0;
//     topClock.hidden = botClock.hidden = !timed;
//     // Online dot: the opponent sits at the top; show it only once the socket has told us something.
//     topDot.hidden = botDot.hidden = true;
//     if (me && opponentOnline !== null) {
//       topDot.hidden = false;
//       topDot.dataset.online = String(opponentOnline);
//       topDot.title = opponentOnline ? "Online" : "Offline";
//     }
//     tickClocks();

//     // status
//     if (s.status === "pending") statusEl.textContent = "Waiting for an opponent to join…";
//     else if (s.status === "completed") statusEl.textContent = resultText(s);
//     else if (!me) statusEl.textContent = `You are not a player in this game, so you can watch but not move. ${s.turnColor === "w" ? "White" : "Black"} to move.`;
//     else if (s.drawOffer && s.drawOffer !== me) statusEl.textContent = "Your opponent offers a draw";
//     else if (s.drawOffer === me) statusEl.textContent = "Draw offered. Waiting for a reply";
//     else statusEl.textContent = s.turnColor === me ? "Your move" : "Opponent's move";
//     statusEl.dataset.tone = s.status === "completed" ? "done" : s.status === "active" && s.turnColor === me ? "mine" : "";

//     // actions
//     actions.replaceChildren();
//     const btn = (label: string, fn: () => Promise<unknown>, cls = "btn btn--ghost btn--sm", confirmText?: string) => {
//       const b = el("button", cls, label); b.type = "button";
//       b.addEventListener("click", async () => {
//         if (confirmText && !window.confirm(confirmText)) return;
//         b.disabled = true; showError("");
//         try { const r = await fn(); if (r && typeof r === "object" && "id" in (r as object)) applyState(r as ChessState); }
//         catch (err) { showError(describeError(err)); await refresh(); }
//         finally { b.disabled = false; }
//       });
//       actions.append(b);
//     };
//     if (s.status === "pending" && me) { // only the creator is seated while pending
//       btn("Cancel game", async () => { await chessApi.cancel(groupId, gameId); opts.onExit(); }, "btn btn--ghost btn--sm", "Cancel this game?");
//     }
//     if (s.status === "active" && me) {
//       if (s.drawOffer && s.drawOffer !== me) {
//         btn("Accept draw", () => chessApi.acceptDraw(groupId, gameId), "btn btn--sm");
//         btn("Decline", () => chessApi.declineDraw(groupId, gameId));
//       } else if (!s.drawOffer) btn("Offer draw", () => chessApi.offerDraw(groupId, gameId));
//       btn("Resign", () => chessApi.resign(groupId, gameId), "btn btn--ghost btn--sm", "Resign this game?");
//     }
//     if (s.status === "completed") btn("Back to lobby", async () => opts.onExit(), "btn btn--sm");

//     // moves: "1. e4 e5"
//     movesEl.replaceChildren();
//     for (let i = 0; i < s.moves.length; i += 2) {
//       const li = el("li", "ch-moves__row");
//       li.append(el("span", "ch-moves__n", `${s.moves[i].moveNumber}.`), el("span", "", s.moves[i].san), el("span", "", s.moves[i + 1]?.san ?? ""));
//       movesEl.append(li);
//     }
//     movesEl.scrollTop = movesEl.scrollHeight;
//   }

//   function tickClocks() {
//     const s = state;
//     if (!s || s.clock.initialSeconds <= 0) return;
//     const me = myColor();
//     const bottom: Color = me ?? "w";
//     const top: Color = bottom === "w" ? "b" : "w";
//     const paint = (node: HTMLElement, c: Color) => {
//       const ms = clockMs(c);
//       node.textContent = ms == null ? "" : fmtClock(ms);
//       node.classList.toggle("is-running", s.status === "active" && s.turnColor === c);
//       node.classList.toggle("is-low", ms != null && ms < 20_000 && s.status === "active");
//     };
//     paint(topClock, top);
//     paint(botClock, bottom);

//     // The side to move ran out. Nobody is moving, so ask the server to end the game (once).
//     if (s.status === "active" && me && !timeoutSent) {
//       const ms = clockMs(s.turnColor);
//       if (ms !== null && ms <= 0) {
//         timeoutSent = true;
//         void chessApi.timeout(groupId, gameId).then(applyState).catch(() => { timeoutSent = false; void refresh(); });
//       }
//     }
//   }
//   const clockTimer = window.setInterval(tickClocks, 100);

//   /* ---------- realtime ---------- */
//   const onEvent = (e: ChessEvent) => {
//     if (e.state) applyState(e.state);
//     switch (e.type) {
//       case "opponent.connected": if (e.userId !== meUserId) { opponentOnline = true; render(); } break;
//       case "opponent.disconnected": if (e.userId !== meUserId) { opponentOnline = false; render(); } break;
//       case "draw.offer":
//       case "draw.decline": void refresh(); break; // these events carry no state
//     }
//   };
//   // The socket is a speed-up, not a requirement: only players may open it, and if it is down
//   // (or refused) the game keeps working by polling the server every few seconds.
//   let socket: ChessSocket | null = null;
//   let pollTimer: number | undefined;
//   const setPolling = (on: boolean) => {
//     window.clearInterval(pollTimer);
//     pollTimer = undefined;
//     if (on) pollTimer = window.setInterval(() => { if (!document.hidden && state?.status !== "completed" && !busy) void refresh(); }, 3000);
//   };
//   function ensureSocket() {
//     if (socket || destroyed || !myColor()) return;
//     setPolling(true); // until the socket proves itself
//     socket = openChessSocket(groupId, gameId, onEvent, (open) => {
//       setPolling(!open);
//       if (open) void refresh();
//     });
//   }
//   void refresh();

//   return {
//     destroy() {
//       destroyed = true;
//       window.clearInterval(clockTimer);
//       socket?.close();
//       window.clearInterval(pollTimer);
//       resizeObs?.disconnect();
//       cg?.destroy();
//       container.replaceChildren();
//     },
//   };
// }