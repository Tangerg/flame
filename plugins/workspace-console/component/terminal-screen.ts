import { SearchAddon } from "@xterm/addon-search";
import { Terminal } from "@xterm/xterm";
import { isFindKey } from "@flame/ui";
import { font, fontSize } from "@flame/ui/tokens.stylex";
import type { Output, Size } from "./channel";
import { CommandMarks, readRows } from "./command-marks";
import { cellSize, readColors, readFont } from "./screen-appearance";
import {
  addressTarget,
  type Follow,
  linksIn,
  localAddresses,
  whenPressed,
} from "./screen-links";

/** The largest terminal that the console takes. */
const LARGEST: Size = { width: 500, height: 300 };
/** The width of the scroll bar, which also shows where found text is. */
const RAIL_WIDTH = 10;
/** How long a pane has to keep a size before its program hears of it. */
const SETTLED_MS = 100;
/** How many matches are marked and counted. */
const MOST_FOUND = 1000;
/** How many local addresses are offered. */
const MOST_ADDRESSES = 4;

/** What a terminal answers on its own when a program asks it. */
const ANSWER = /^\x1b(?:\[[?>]?[\d;$]*[cnRty]|[\]P].)/u;

/** The keys of text fields, as shells know them. */
const LINE_KEYS: Readonly<Record<string, string>> = {
  ArrowLeft: "\x01",
  ArrowUp: "\x01",
  ArrowRight: "\x05",
  ArrowDown: "\x05",
  Backspace: "\x15",
  Delete: "\x0b",
};

export interface Found {
  /** The place of the match in sight, unless there are too many to count. */
  current?: number;
  total: number;
}

/** What a screen tells the view around it. */
export interface ScreenEvents {
  onInput(data: string): void;
  /** There is room for a terminal of another size now. */
  onRoom(size: Size): void;
  onFind(): void;
  onFound(found: Found): void;
  onCommandEnd(status: number): void;
  follow: Follow;
}

/** A terminal in an element, which gives it its room. */
export class TerminalScreen {
  readonly #terminal: Terminal;
  readonly #search = new SearchAddon({ highlightLimit: MOST_FOUND });
  readonly #events: ScreenEvents;
  readonly #box: HTMLDivElement;
  readonly #lifetime = new AbortController();
  readonly commands: CommandMarks;
  #settling: ReturnType<typeof setTimeout> | undefined;
  #label = "";
  #colors: ReturnType<typeof readColors> | undefined;
  #isFinding = false;
  #isKeyDown = false;
  #room: Size | undefined;
  /** Or else another window gave the terminal its size. */
  #isOwnSize = true;
  /** No program is there any more to hear of a size. */
  #isOver = false;
  /** The size that it has once everything is written that waits. */
  #size: Size | undefined;
  /** What programs asked before this view came is answered already. */
  #isReplaying = true;

  constructor(element: HTMLElement, directory: string, events: ScreenEvents) {
    this.#events = events;
    const box = element.ownerDocument.createElement("div");
    Object.assign(box.style, {
      height: "100%",
      overflow: "hidden",
      fontFamily: font.mono,
      fontSize: fontSize.code,
    });
    element.append(box);
    this.#box = box;

    const terminal = new Terminal({
      // Found text is marked with decorations, which are a proposal still.
      allowProposedApi: true,
      allowTransparency: true,
      cursorBlink: true,
      cursorStyle: "bar",
      cursorInactiveStyle: "outline",
      // Programs choose their colors for one ground, mostly a dark one.
      minimumContrastRatio: 4.5,
      overviewRuler: { width: RAIL_WIDTH },
      screenReaderMode: true,
      scrollback: 10_000,
      linkHandler: {
        allowNonHttpProtocols: true,
        activate: (event, address) => {
          const target = addressTarget(address);
          const open = target && events.follow(target);
          if (open) whenPressed(terminal, open)(event);
        },
      },
    });
    this.#terminal = terminal;
    terminal.loadAddon(this.#search);
    this.commands = new CommandMarks(terminal, directory, (status) => {
      if (!this.#isReplaying) events.onCommandEnd(status);
    });
    terminal.registerLinkProvider(
      linksIn(
        terminal,
        (row) => this.commands.directoryAt(row),
        (target) => events.follow(target),
      ),
    );
    terminal.attachCustomKeyEventHandler((event) => this.#press(event));
    terminal.onData((data) => {
      if (!this.#isReplaying || !ANSWER.test(data)) events.onInput(data);
    });
    terminal.onResize(() => this.#settle());
    this.#search.onDidChangeResults(({ resultIndex, resultCount }) =>
      events.onFound({
        current: resultIndex < 0 ? undefined : resultIndex + 1,
        total: resultCount,
      }),
    );

    const resizes = new ResizeObserver(() => {
      this.#place();
      clearTimeout(this.#settling);
      this.#settling = setTimeout(() => this.#measure(), SETTLED_MS);
    });
    resizes.observe(box);
    const appearance = new MutationObserver(() => void this.#dress());
    appearance.observe(element.ownerDocument.documentElement, {
      attributes: true,
      attributeFilter: ["class", "style", "data-theme"],
    });
    this.#lifetime.signal.addEventListener("abort", () => {
      resizes.disconnect();
      appearance.disconnect();
    });
    void this.#dress();
  }

  dispose() {
    this.#lifetime.abort();
    clearTimeout(this.#settling);
    this.commands.dispose();
    this.#terminal.dispose();
    this.#box.remove();
  }

  /** Where the reader types, as soon as there is anything to see. */
  get field(): HTMLElement | undefined {
    return this.#terminal.textarea;
  }

  name(label: string) {
    this.#label = label;
    this.field?.setAttribute("aria-label", label);
  }

  /** Calls done when the output is on the screen. */
  write({ data, width, height, start }: Output, done: () => void) {
    if (start || this.#size?.width !== width || this.#size.height !== height) {
      this.#size = { width, height };
      // What came before belongs to the old size, and may still wait.
      this.#terminal.write("", () => {
        if (start) {
          this.#isReplaying = true;
          this.commands.forget();
          this.#terminal.reset();
        }
        this.#resize({ width, height });
      });
    }
    this.#terminal.write(data ? bytesOf(data) : "", done);
  }

  /** What is written from here on happens now. */
  goLive(done: () => void) {
    this.#terminal.write("", () => {
      this.#isReplaying = false;
      done();
    });
  }

  /** The program is gone, and nothing can be typed any more. */
  end() {
    this.#terminal.write("\x1b[?25l", () => {
      this.#isOver = true;
      this.#fill();
    });
  }

  get selection() {
    return this.#terminal.getSelection();
  }

  /** What can be seen now. */
  get visibleText() {
    const { viewportY } = this.#terminal.buffer.active;
    return readRows(this.#terminal, viewportY, viewportY + this.#terminal.rows);
  }

  /** The latest addresses of this computer on the screen and above it. */
  get localAddresses() {
    const { length } = this.#terminal.buffer.active;
    return localAddresses(readRows(this.#terminal, 0, length), MOST_ADDRESSES);
  }

  /** Where the shell is, or was when it wrote what can be seen. */
  get directory() {
    return this.commands.directoryAt(this.#terminal.buffer.active.viewportY);
  }

  reveal(line: number) {
    this.#terminal.scrollToLine(line);
  }

  /** Goes to the next match above the current one or below it. */
  find(query: string, direction: "previous" | "next") {
    if (!this.#colors) return;
    if (!this.#isFinding) {
      this.#isFinding = true;
      this.#paint();
    }
    const { found, current } = this.#colors;
    const decorations = {
      matchBackground: found,
      matchOverviewRuler: current,
      activeMatchBackground: current,
      activeMatchColorOverviewRuler: current,
    };
    if (direction === "next") {
      this.#search.findNext(query, { decorations });
    } else {
      this.#search.findPrevious(query, { decorations });
    }
  }

  stopFinding() {
    this.#isFinding = false;
    this.#search.clearDecorations();
    this.#paint();
  }

  #press(event: KeyboardEvent) {
    this.#isKeyDown = event.type !== "keyup";
    if (event.type !== "keydown") return true;
    if (isFindKey(event)) {
      event.preventDefault();
      this.#events.onFind();
      return false;
    }
    const { key, metaKey, ctrlKey, altKey, shiftKey } = event;
    const line = LINE_KEYS[key];
    if (line && metaKey && !ctrlKey && !altKey && !shiftKey) {
      event.preventDefault();
      this.#terminal.input(line);
      return false;
    }
    if (altKey) {
      // Some keyboards have their brackets, or the accents, only with Option.
      this.#terminal.options.macOptionIsMeta = !/^(?:[!-~]|Dead)$/u.test(key);
    }
    return true;
  }

  /**
   * Takes what comes without a key, such as an emoji from its picker. The
   * terminal leaves that out while it serves screen readers.
   */
  #insert({ data, inputType }: InputEvent) {
    if (data && inputType === "insertText" && !this.#isKeyDown) {
      this.#terminal.input(data);
    }
  }

  /** Takes the font and the colors of the place, at first and after a change. */
  async #dress() {
    const { fonts } = this.#box.ownerDocument;
    const face = readFont(this.#box);
    // A font that comes later would leave the cells in the size of another one.
    await Promise.allSettled([
      fonts.load(face.fontSize + "px " + face.fontFamily),
    ]);
    if (this.#lifetime.signal.aborted) return;
    Object.assign(this.#terminal.options, readFont(this.#box));
    this.#colors = readColors(this.#box);
    this.#paint();
    if (!this.#terminal.element) {
      this.#terminal.open(this.#box);
      this.#terminal.textarea?.addEventListener("input", (event) =>
        this.#insert(event as InputEvent),
      );
      this.name(this.#label);
    }
    this.#measure();
  }

  #paint() {
    if (!this.#colors) return;
    const { theme, current } = this.#colors;
    this.#terminal.options.theme = this.#isFinding
      ? { ...theme, selectionInactiveBackground: current }
      : theme;
  }

  #measure() {
    if (!this.#terminal.element) return;
    const { offsetWidth, offsetHeight } = this.#box;
    const cell = cellSize(this.#terminal.options);
    const columns = Math.floor((offsetWidth - RAIL_WIDTH) / cell.width);
    const rows = Math.floor(offsetHeight / cell.height);
    // A pane that folds has no room for a moment, which no program should see.
    if (columns <= 2 || rows <= 1) return;
    const width = Math.min(columns, LARGEST.width);
    const height = Math.min(rows, LARGEST.height);
    if (this.#room?.width === width && this.#room.height === height) return;
    this.#room = { width, height };
    this.#fill();
    this.#events.onRoom(this.#room);
  }

  #fill() {
    if (this.#fits) {
      this.#settle();
    } else if (this.#isOver && this.#room) {
      this.#resize(this.#room);
    }
    // Otherwise it follows when the program has heard of its room.
  }

  #resize({ width, height }: Size) {
    // Its lines break elsewhere, and the selection would cover other text.
    if (width !== this.#terminal.cols) this.#terminal.clearSelection();
    this.#terminal.resize(width, height);
  }

  get #fits() {
    const { cols, rows } = this.#terminal;
    return this.#room?.width === cols && this.#room.height === rows;
  }

  #settle() {
    this.#isOwnSize = this.#fits;
    this.#box.style.overflow = this.#isOwnSize ? "hidden" : "auto";
    this.#place();
  }

  /**
   * Puts the lines where they will stand once the terminal has the size of its
   * room, so that they do not jump then. The rows below the cursor go first.
   */
  #place() {
    const { element, rows, options, buffer } = this.#terminal;
    if (!element) return;
    const { baseY, cursorY } = buffer.active;
    const { height } = cellSize(options);
    const added = Math.floor(this.#box.offsetHeight / height) - rows;
    const below = rows - 1 - cursorY;
    const shift =
      added < 0
        ? Math.min(0, added + below)
        : below === 0
          ? Math.min(added, baseY)
          : 0;
    element.style.marginBlockStart = this.#isOwnSize
      ? shift * height + "px"
      : "";
    this.#box.scrollTop = this.#isOwnSize ? 0 : -shift * height;
  }
}

function bytesOf(base64: string) {
  const letters = atob(base64);
  const bytes = new Uint8Array(letters.length);
  for (let at = 0; at < letters.length; at++) {
    bytes[at] = letters.charCodeAt(at);
  }
  return bytes;
}
