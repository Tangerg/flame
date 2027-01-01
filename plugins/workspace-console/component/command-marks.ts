import type { IDisposable, IMarker, Terminal } from "@xterm/xterm";
import { pathOf } from "./screen-links";

/** The most lines of output that are handed on with a command. */
const LONGEST_OUTPUT = 1000;
/** ⌃C ends a command with it, which is no failure. */
const INTERRUPTED = 130;

/** The text in some rows, in which a line that went on is whole again. */
export function readRows(terminal: Terminal, from: number, to: number) {
  const { active } = terminal.buffer;
  const lines: string[] = [];
  for (let row = from; row < Math.min(to, active.length); row++) {
    const line = active.getLine(row)!;
    const text = line.translateToString(!active.getLine(row + 1)?.isWrapped);
    if (line.isWrapped && lines.length > 0) {
      lines[lines.length - 1] += text;
    } else {
      lines.push(text);
    }
  }
  return lines.join("\n").trimEnd();
}

interface EndedCommand {
  /** What was typed, if the shell tells. Otherwise the prompt shows it. */
  name?: string;
  directory: string;
  from: IMarker;
  to: IMarker;
}

/**
 * Follows the marks that a shell writes around its commands (OSC 133 and 633).
 * Any program can write the same, so they are good for nothing but display.
 */
export class CommandMarks {
  readonly #terminal: Terminal;
  readonly #onEnded: (status: number) => void;
  readonly #handlers: readonly IDisposable[];
  readonly #start: string;
  #directory: string;
  #prompts: { directory: string; at: IMarker }[] = [];
  /** What came after the last prompt. */
  #current: { name?: string; output?: IMarker } = {};
  #last: EndedCommand | undefined;
  #failure: IMarker | undefined;

  constructor(
    terminal: Terminal,
    directory: string,
    onEnded: (status: number) => void,
  ) {
    this.#terminal = terminal;
    this.#onEnded = onEnded;
    this.#start = this.#directory = directory;
    const { parser } = terminal;
    const read = (mark: string) => this.#read(mark);
    this.#handlers = [
      parser.registerOscHandler(133, read),
      parser.registerOscHandler(633, read),
      parser.registerOscHandler(7, (address) => {
        this.#directory = pathOf(address) ?? this.#directory;
        return true;
      }),
    ];
  }

  /** The terminal begins anew. */
  forget() {
    this.#directory = this.#start;
    this.#prompts = [];
    this.#current = {};
    this.#last = this.#failure = undefined;
  }

  dispose() {
    for (const handler of this.#handlers) {
      handler.dispose();
    }
  }

  get isRunning() {
    return !!this.#current.output;
  }

  /** Where the shell was when it wrote the row. */
  directoryAt(row: number) {
    const prompt = this.#prompts.findLast(
      ({ at }) => !at.isDisposed && at.line <= row,
    );
    return prompt?.directory ?? this.#directory;
  }

  /** The last command that ended, with what it wrote. */
  last() {
    if (!this.#last || this.#last.to.isDisposed) return;
    const { name, directory, from, to } = this.#last;
    const end = to.line;
    const start = Math.max(0, from.line, end - LONGEST_OUTPUT);
    const lines = [readRows(this.#terminal, start, end)];
    if (from.isDisposed || start > from.line) lines.unshift("…");
    if (name) lines.unshift("$ " + name);
    return { name, directory, text: lines.join("\n").trimEnd() };
  }

  /** The line on which the last command that failed began. */
  get failure() {
    return this.#failure?.isDisposed ? undefined : this.#failure?.line;
  }

  #read(mark: string) {
    if (mark.startsWith("P;Cwd=")) {
      this.#directory = mark.slice(6);
      return true;
    }
    const { active } = this.#terminal.buffer;
    if (active.type !== "normal") return true;
    const [kind, ...rest] = mark.split(";");
    switch (kind) {
      case "A":
        while (this.#prompts[0]?.at.isDisposed) {
          this.#prompts.shift();
        }
        this.#prompts.push({
          directory: this.#directory,
          at: this.#terminal.registerMarker(),
        });
        this.#current = {};
        break;
      case "E":
        this.#current.name = rest.join(";");
        break;
      case "C":
        this.#current.output = this.#terminal.registerMarker();
        break;
      case "D":
        this.#end(Number(rest[0]));
        break;
    }
    return true;
  }

  #end(status: number) {
    const { name, output } = this.#current;
    this.#current = {};
    const prompt = this.#prompts.at(-1);
    if (!output || !prompt || !(status >= 0 && status < 256)) return;
    const isLineOpen = this.#terminal.buffer.active.cursorX > 0;
    // Clearing the screen leaves the prompt there, but not its mark.
    const began = prompt.at.isDisposed ? output : prompt.at;
    this.#last = {
      name,
      directory: prompt.directory,
      from: name ? output : began,
      to: this.#terminal.registerMarker(isLineOpen ? 1 : 0),
    };
    if (status && status !== INTERRUPTED) this.#failure = began;
    this.#onEnded(status);
  }
}
