export type TextInk = "muted" | "danger" | "success" | "warning" | "accent";

export interface TextStyle {
  readonly ink?: TextInk;
  readonly bold?: boolean;
  readonly dim?: boolean;
  readonly underline?: boolean;
}

export interface TextSpan {
  readonly text: string;
  readonly style: TextStyle;
}

/** A line as a terminal leaves it, so finding and copying read the shown words. */
export interface TerminalLine {
  readonly text: string;
  readonly spans: readonly TextSpan[];
}

const INKS: readonly TextInk[] = [
  "muted",
  "danger",
  "success",
  "warning",
  "accent",
  "accent",
  "accent",
  "muted",
];
const PLAIN: TextStyle = {};

// Select Graphic Rendition codes Flame presents; others leave the style unchanged.
const SGR: Readonly<Record<number, (style: TextStyle) => TextStyle>> = {
  0: () => PLAIN,
  1: (style) => ({ ...style, bold: true }),
  2: (style) => ({ ...style, dim: true }),
  4: (style) => ({ ...style, underline: true }),
  22: (style) => ({ ...style, bold: undefined, dim: undefined }),
  24: (style) => ({ ...style, underline: undefined }),
  39: (style) => ({ ...style, ink: undefined }),
};

function inkCode(code: number): TextInk | undefined {
  if (code >= 30 && code <= 37) return INKS[code - 30];
  if (code >= 90 && code <= 97) return INKS[code - 90];
  return undefined;
}

function styled(style: TextStyle, params: string): TextStyle {
  const codes = params.split(";");
  let next = style;
  for (let index = 0; index < codes.length; index++) {
    const code = Number.parseInt(codes[index]!, 10) || 0;
    const ink = inkCode(code);
    if (ink) next = { ...next, ink };
    // Extended colours carry their own arguments: 5;n, 2;r;g;b or colons.
    else if (code === 38 || code === 48)
      index += codes[index]!.includes(":")
        ? 0
        : codes[index + 1] === "5"
          ? 2
          : 4;
    else next = SGR[code]?.(next) ?? next;
  }
  return next;
}

function sameStyle(left: TextStyle, right: TextStyle): boolean {
  return (
    left.ink === right.ink &&
    left.bold === right.bold &&
    left.dim === right.dim &&
    left.underline === right.underline
  );
}

// Control sequences, strings such as window titles, and the remaining escapes.
const CONTROL =
  // eslint-disable-next-line no-control-regex -- Terminal output is written with these bytes.
  /\u001b(?:\[([0-?]*)[ -/]*([@-~])|[\]PX^_][^\u0007\u001b]*(?:\u0007|\u001b\\|(?=\u001b))|[ -/]*[0-~])|\r?\n|[\u0000-\u0008\u000b-\u001f\u007f]/g;
const UNFINISHED =
  // eslint-disable-next-line no-control-regex -- As above.
  /\u001b(?:\[[0-?]*[ -/]*|[\]PX^_][^\u0007\u001b]*\u001b?|[ -/]*)$/;

/** Reads what a command writes, piece by piece, into the lines it leaves. */
export class TerminalText {
  #lines: TerminalLine[] = [];
  #open: TextSpan[] = [];
  #style = PLAIN;
  // What follows a carriage return takes the place of the line, as progress does.
  #returned = false;
  #unfinished = "";

  append(piece: string): void {
    const input = this.#unfinished + piece;
    this.#unfinished = UNFINISHED.exec(input)?.[0] ?? "";
    const text = input.slice(0, input.length - this.#unfinished.length);
    let at = 0;
    for (const { index, 0: control, 1: params, 2: final } of text.matchAll(
      CONTROL,
    )) {
      this.#write(text.slice(at, index));
      at = index + control.length;
      if (control.endsWith("\n")) this.#break();
      else if (control === "\r") this.#returned = true;
      else if (final === "m" && /^[\d;:]*$/.test(params!))
        this.#style = styled(this.#style, params!);
      else if (final === "K") this.#erase(params!);
    }
    this.#write(text.slice(at));
  }

  /** The lines so far. A line keeps its identity once it has ended. */
  lines(): readonly TerminalLine[] {
    return this.#open.length > 0
      ? [...this.#lines, lineOf(this.#open)]
      : [...this.#lines];
  }

  #write(text: string): void {
    if (!text) return;
    if (this.#returned) this.#open = [];
    this.#returned = false;
    const last = this.#open.at(-1);
    this.#open =
      last && sameStyle(last.style, this.#style)
        ? [
            ...this.#open.slice(0, -1),
            { text: last.text + text, style: last.style },
          ]
        : [...this.#open, { text, style: this.#style }];
  }

  #break(): void {
    this.#lines.push(lineOf(this.#open));
    this.#open = [];
    this.#returned = false;
  }

  #erase(params: string): void {
    const all = params === "2";
    if (all || (this.#returned && (params === "" || params === "0")))
      this.#open = [];
  }
}

function lineOf(spans: readonly TextSpan[]): TerminalLine {
  return { text: spans.map(({ text }) => text).join(""), spans };
}

export function terminalLines(text: string): readonly TerminalLine[] {
  const terminal = new TerminalText();
  terminal.append(text);
  return terminal.lines();
}

export function plainText(lines: readonly TerminalLine[]): string {
  return lines.map(({ text }) => text).join("\n");
}

/** The words a terminal would show for `input`. */
export function ansiText(input: string): string {
  return plainText(terminalLines(input));
}
