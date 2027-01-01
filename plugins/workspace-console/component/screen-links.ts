import type { ILink, ILinkProvider, Terminal } from "@xterm/xterm";

/** Where a link on the screen leads. */
export type LinkTarget =
  | { kind: "page"; href: string }
  | { kind: "file"; path: string; line?: number };

/** What a press on the link does, or nothing when it leads nowhere from here. */
export type Follow = (target: LinkTarget) => (() => void) | undefined;

const links =
  /https?:\/\/[^\s<>"'`]+|(?:localhost|127\.0\.0\.1|\[::1\]):\d{1,5}(?:\/[^\s<>"'`]*)?|(?:[\w./@+-]+\/)*[\w.-]+\.[\w-]+:\d+(?::\d+)?/giu;
const place = /^(.+\.[\w-]+):(\d+)(?::\d+)?$/u;
const local = /^(?:localhost|127\.0\.0\.1|\[::1\]):/iu;

/** How many rows around the pointer belong to the same line at most. */
const REACH = 20;

/** Leaves out what ends the sentence around an address. */
function bare(text: string) {
  const ending = /[({[]/u.test(text) ? /[.,;:!?]+$/u : /[.,;:!?)}\]]+$/u;
  return text.replace(ending, "");
}

function absolutePath(directory: string, path: string) {
  const whole = path.startsWith("/") ? path : directory + "/" + path;
  const parts: string[] = [];
  for (const part of whole.split("/")) {
    if (part === "..") {
      parts.pop();
    } else if (part && part !== ".") {
      parts.push(part);
    }
  }
  return "/" + parts.join("/");
}

/** The path in the address of a file. */
export function pathOf(address: string) {
  const url = URL.parse(address);
  if (url?.protocol !== "file:") return;
  try {
    return decodeURIComponent(url.pathname);
  } catch (error) {
    if (error instanceof URIError) return;
    throw error;
  }
}

/** Where an address leads that a program marked as a link. */
export function addressTarget(address: string): LinkTarget | undefined {
  const path = pathOf(address);
  return path === undefined ? pageTarget(address) : { kind: "file", path };
}

/** A password in an address must not end up in the history of a browser. */
function pageTarget(address: string): LinkTarget | undefined {
  const url = URL.parse(address);
  return url &&
    /^https?:$/u.test(url.protocol) &&
    !url.username &&
    !url.password
    ? { kind: "page", href: url.href }
    : undefined;
}

function targetOf(text: string, directory: string): LinkTarget | undefined {
  if (/^https?:/iu.test(text)) return pageTarget(text);
  if (local.test(text)) return pageTarget("http://" + text);
  const file = place.exec(text);
  const line = Number(file?.[2]);
  if (!file || !Number.isSafeInteger(line) || line <= 0) return;
  return { kind: "file", path: absolutePath(directory, file[1]!), line };
}

/** The whole line of a row, and the cell in which each of its units stands. */
function readLine({ buffer: { active } }: Terminal, row: number) {
  let first = row;
  while (row - first < REACH && active.getLine(first)?.isWrapped) {
    first--;
  }
  let text = "";
  const cells: { x: number; y: number; width: number }[] = [];
  for (let y = first; y <= row + REACH; y++) {
    const line = active.getLine(y);
    if (!line || (y > first && !line.isWrapped)) break;
    for (let x = 0; x < line.length; x++) {
      const cell = line.getCell(x);
      const width = cell?.getWidth();
      if (!cell || !width) continue;
      const letters = cell.getChars() || " ";
      text += letters;
      for (let unit = 0; unit < letters.length; unit++) {
        cells.push({ x: x + 1, y: y + 1, width });
      }
    }
  }
  return { text, cells };
}

/** Finds addresses and places in files, also where a line goes on in the next row. */
export function linksIn(
  terminal: Terminal,
  directoryAt: (row: number) => string,
  follow: Follow,
): ILinkProvider {
  return {
    provideLinks(number, callback) {
      const row = number - 1;
      const { text, cells } = readLine(terminal, row);
      const found: ILink[] = [];
      for (const match of text.matchAll(links)) {
        const value = bare(match[0]);
        const start = cells[match.index]!;
        const end = cells[match.index + value.length - 1]!;
        if (start.y > number || end.y < number) continue;
        const target = targetOf(value, directoryAt(row));
        const open = target && follow(target);
        if (!open) continue;
        found.push({
          text: value,
          range: { start, end: { x: end.x + end.width - 1, y: end.y } },
          activate: whenPressed(terminal, open),
        });
      }
      callback(found);
    },
  };
}

/** A press that selects text, or asks for a menu, follows no link. */
export function whenPressed(terminal: Terminal, open: () => void) {
  return ({ button }: MouseEvent) => {
    if (button === 0 && !terminal.hasSelection()) open();
  };
}

/**
 * The local addresses in a text, the latest first. An address in a log is no
 * proof that something listens there.
 */
export function localAddresses(text: string, most: number) {
  const origins = new Set<string>();
  const addresses =
    /(?<![\w.@-])(?:https?:\/\/)?(?:localhost|127\.0\.0\.1|\[::1\]):\d{1,5}(?![\w.@-])/giu;
  const all = [...text.matchAll(addresses)].reverse();
  for (const [address] of all) {
    const url = URL.parse(
      address.includes("://") ? address : "http://" + address,
    );
    if (url) origins.add(url.origin);
    if (origins.size === most) break;
  }
  return [...origins];
}
