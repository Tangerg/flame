import { quoteSourceProps } from "@flame/ui";

export interface FileQuote {
  readonly path: string;
  readonly sha256: string;
}
export interface FileReference extends FileQuote {
  readonly kind: "file";
  readonly sessionId?: string;
  readonly startLine: number;
  readonly endLine: number;
}

const PATH = "data-quote-file-path";
const VERSION = "data-quote-file-version";
const SESSION = "data-quote-file-session";

export function fileQuoteSourceProps(path: string, version: FileQuote, sessionId?: string) {
  const source = quoteSourceProps({ kind: "file", path });
  if (!sessionId) return source;
  return {
    ...source,
    [PATH]: version.path,
    [VERSION]: version.sha256,
    [SESSION]: sessionId,
  };
}

function readVersion(path: string | null, sha256: string | null): FileQuote | undefined {
  if (
    !path ||
    !path.startsWith("/") ||
    path.includes("\0") ||
    !sha256 ||
    !/^[0-9a-f]{64}$/u.test(sha256)
  ) {
    return;
  }
  return { path, sha256 };
}

export function capturedFileReference(
  reader: HTMLElement,
  [startLine, endLine]: [number, number],
): FileReference | undefined {
  const version = readVersion(reader.getAttribute(PATH), reader.getAttribute(VERSION));
  if (!version) return;
  return {
    kind: "file",
    ...version,
    sessionId: reader.getAttribute(SESSION) || undefined,
    startLine,
    endLine,
  };
}

export function fileReferenceHref({ sessionId, path, sha256, startLine, endLine }: FileReference) {
  const address = new URLSearchParams({
    path,
    sha256,
    start: String(startLine),
    end: String(endLine),
  });
  if (sessionId) address.set("session", sessionId);
  return `flame://file?${address}`;
}

export function readFileReference(link: URL): FileReference | undefined {
  if (
    link.protocol !== "flame:" ||
    link.host !== "file" ||
    link.username ||
    link.password ||
    link.pathname ||
    link.hash
  ) {
    return;
  }
  const version = readVersion(link.searchParams.get("path"), link.searchParams.get("sha256"));
  const start = link.searchParams.get("start");
  const end = link.searchParams.get("end");
  const sessionId = link.searchParams.get("session") || undefined;
  if (
    !version ||
    !start ||
    !/^[1-9]\d*$/u.test(start) ||
    !end ||
    !/^[1-9]\d*$/u.test(end) ||
    link.searchParams.size !== (sessionId ? 5 : 4)
  ) {
    return;
  }
  const startLine = Number(start);
  const endLine = Number(end);
  if (!Number.isSafeInteger(startLine) || !Number.isSafeInteger(endLine) || endLine < startLine) {
    return;
  }
  return { kind: "file", ...version, sessionId, startLine, endLine };
}
