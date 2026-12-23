import type { ILink, IMarker, Terminal } from "@xterm/xterm";
import type { WorkbenchContext } from "@flame/component-sdk";

export function screenText(
  term: Terminal,
  first = term.buffer.active.viewportY,
  end = first + term.rows,
) {
  const buffer = term.buffer.active;
  const lines: string[] = [];
  for (let index = first; index < Math.min(end, buffer.length); index++) {
    const line = buffer.getLine(index);
    if (!line) continue;
    const value = line.translateToString(true);
    if (line.isWrapped && lines.length) lines[lines.length - 1] += value;
    else lines.push(value);
  }
  return lines.join("\n").trimEnd();
}

export type CommandResult = {
  directory: string;
  status: number;
  text: string;
  marker: IMarker;
  clipped: boolean;
};

// Only a user click inspects scrollback. An address in a log is neither a
// listening-port probe nor authority to navigate, read or forward its query.
export function localAddresses(term: Terminal) {
  const origins = new Set<string>();
  const text = screenText(term, 0, term.buffer.active.length);
  const addresses =
    /(?:https?:\/\/)?(?:localhost|127\.0\.0\.1|\[::1\]):\d{1,5}(?![\w.@-])/giu;
  for (const match of text.matchAll(addresses)) {
    if (match.index && /[\w.@-]/u.test(text[match.index - 1]!)) continue;
    const origin = URL.parse(
      match[0].includes("://") ? match[0] : "http://" + match[0],
    );
    if (origin) origins.add(origin.origin);
  }
  return [...origins];
}

function workspacePath(root: string, cwd: string, file: string) {
  const parts: string[] = [];
  for (const part of (file.startsWith("/") ? file : cwd + "/" + file).split(
    "/",
  )) {
    if (!part || part === ".") continue;
    if (part === "..") parts.pop();
    else parts.push(part);
  }
  const path = "/" + parts.join("/");
  const prefix = root.replace(/\/+$/u, "") + "/";
  return path.startsWith(prefix) ? path.slice(prefix.length) : undefined;
}

export function integrate(
  term: Terminal,
  context: WorkbenchContext,
  root: string,
  origin: HTMLElement,
  directory: (value: string) => void,
  completed: (result: CommandResult) => void,
  integrated: () => void,
) {
  let cwd = root;
  const prompts = new Map<IMarker, string>();
  let current: IMarker | undefined;
  const change = (value: string) => {
    if (!value.startsWith("/") || /[\x00-\x1f\x7f]/u.test(value)) return;
    cwd = value;
    directory(value);
  };
  const osc7 = term.parser.registerOscHandler(7, (data) => {
    try {
      const url = new URL(data);
      if (url.protocol === "file:") change(decodeURIComponent(url.pathname));
    } catch (error) {
      if (!(error instanceof TypeError || error instanceof URIError))
        throw error;
    }
    return true;
  });
  const handle = (data: string) => {
    if (data.startsWith("P;Cwd=")) {
      change(data.slice(6));
      return true;
    }
    if (term.buffer.active.type !== "normal") return false;
    const [code, argument] = data.split(";");
    if (code === "A") {
      integrated();
      const mark = term.registerMarker();
      prompts.set(mark, cwd);
      mark.onDispose(() => prompts.delete(mark));
      current = mark;
    } else if (
      code === "D" &&
      current &&
      argument &&
      /^\d{1,3}$/u.test(argument) &&
      Number(argument) <= 255
    ) {
      const buffer = term.buffer.active;
      const text = screenText(
        term,
        Math.max(0, current.line),
        buffer.baseY + buffer.cursorY + (buffer.cursorX ? 1 : 0),
      );
      if (text)
        completed({
          directory: prompts.get(current) ?? cwd,
          status: Number(argument),
          marker: current,
          clipped: current.isDisposed,
          text,
        });
      current = undefined;
    }
    return true;
  };
  const osc133 = term.parser.registerOscHandler(133, handle);
  const osc633 = term.parser.registerOscHandler(633, handle);
  const links = term.registerLinkProvider({
    provideLinks(row, callback) {
      const line = term.buffer.active.getLine(row - 1);
      if (!line) return callback(undefined);
      const text = line.translateToString(true);
      let base = root;
      for (const [mark, path] of prompts) {
        if (mark.line >= row) break;
        base = path;
      }
      const result: ILink[] = [];
      const pattern =
        /https?:\/\/[^\s<>"'\x1b]+|(?:localhost|127\.0\.0\.1|\[::1\]):\d{1,5}(?:\/[^\s<>"']*)?|(?:[\w./@+-]+\/)*[\w.-]+\.[\w-]+:\d+(?::\d+)?/giu;
      for (const match of text.matchAll(pattern)) {
        const value = match[0].replace(/[).,;\]]+$/u, "");
        const file = /^(.+\.[\w-]+):(\d+)(?::\d+)?$/u.exec(value);
        let activate: ILink["activate"];
        if (file && !/^(?:https?:\/\/|127\.0\.0\.1:)/iu.test(value)) {
          const relative = workspacePath(root, base, file[1]!);
          const number = Number(file[2]);
          if (
            !relative ||
            !context.workspaceFiles ||
            !Number.isSafeInteger(number) ||
            number <= 0
          )
            continue;
          activate = () =>
            context.workspaceFiles?.open(
              relative,
              origin,
              () => {
                term.focus();
                return true;
              },
              number,
            );
        } else {
          if (!context.views) continue;
          const url = /^https?:/iu.test(value) ? value : "http://" + value;
          if (!URL.canParse(url)) continue;
          const address = new URL(url);
          if (address.username || address.password) continue;
          activate = () => context.views?.open("browser", address.href, origin);
        }
        // xterm uses cell coordinates. UTF-16 indices drift after wide glyphs.
        const column = (offset: number) => {
          let pos = 0;
          for (let x = 0; x < line.length; x++) {
            const cell = line.getCell(x);
            if (!cell?.getWidth()) continue;
            if (pos >= offset) return x;
            pos += cell.getChars().length || 1;
          }
          return line.length;
        };
        result.push({
          text: value,
          range: {
            start: { x: 1 + column(match.index), y: row },
            end: { x: column(match.index + value.length), y: row },
          },
          activate,
        });
      }
      callback(result);
    },
  });
  return () => {
    links.dispose();
    osc7.dispose();
    osc133.dispose();
    osc633.dispose();
    for (const mark of prompts.keys()) mark.dispose();
  };
}
