// frontend/src/lib/chess/chessDialog.ts
// Pop-ups for the game: draw offer, confirmations, result. Uses the native <dialog>
// (focus trap and Escape for free). It lives on <body>, so it is still visible when
// the Chess tab is not the one on screen.

export interface DialogAction {
  label: string;
  primary?: boolean;
  run?(): void;
}

export interface DialogOptions {
  glyph: string;
  title: string;
  text: string;
  actions: DialogAction[];
  /** Called when closed with Escape, not through a button. */
  onDismiss?(): void;
}

export interface Dialogs {
  /** Opens a pop-up, replacing any pop-up already open. `id` says what it is about. */
  open(id: string, options: DialogOptions): void;
  /** Closes the pop-up if its id starts with `prefix` (or any pop-up, with no prefix). */
  close(prefix?: string): void;
}

export function createDialogs(): Dialogs {
  let current: { id: string; node: HTMLDialogElement } | null = null;

  function close(prefix = "") {
    if (!current || !current.id.startsWith(prefix)) return;
    const { node } = current;
    current = null;
    if (node.open) node.close();
    node.remove();
  }

  function open(id: string, o: DialogOptions) {
    close();
    const make = <K extends keyof HTMLElementTagNameMap>(tag: K, cls: string, text = "") => {
      const e = document.createElement(tag);
      e.className = cls;
      e.textContent = text;
      return e;
    };
    const node = make("dialog", "ch-dialog");
    const title = make("h2", "ch-dialog__title", o.title);
    title.id = "ch-dialog-title";
    node.setAttribute("aria-labelledby", title.id);

    const row = make("div", "ch-dialog__actions");
    for (const a of o.actions) {
      const b = make("button", `btn btn--sm ${a.primary ? "btn--primary" : "btn--ghost"}`, a.label);
      b.type = "button";
      b.addEventListener("click", () => { close(); a.run?.(); });
      row.append(b);
    }
    const glyph = make("div", "ch-dialog__glyph", o.glyph);
    glyph.setAttribute("aria-hidden", "true");
    node.append(glyph, title, make("p", "ch-dialog__text", o.text), row);
    node.addEventListener("cancel", (e) => { e.preventDefault(); close(); o.onDismiss?.(); });

    document.body.append(node);
    current = { id, node };
    node.showModal();
  }

  return { open, close };
}
