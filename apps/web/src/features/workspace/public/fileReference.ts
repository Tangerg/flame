export interface FileVersion {
  readonly path: string;
  readonly sha256: string;
}

export interface FileReference extends FileVersion {
  readonly kind: "file";
  readonly sessionId?: string;
  readonly startLine: number;
  readonly endLine: number;
}

const PATH = "data-quote-file-path";
const VERSION = "data-quote-file-version";
const SESSION = "data-quote-file-session";

export function fileReferenceProps(version?: FileVersion, sessionId?: string) {
  return version ? { [PATH]: version.path, [VERSION]: version.sha256, [SESSION]: sessionId } : {};
}

export function capturedFileReference(
  reader: HTMLElement,
  [startLine, endLine]: [number, number],
): FileReference | undefined {
  const path = reader.getAttribute(PATH);
  const sha256 = reader.getAttribute(VERSION);
  if (!path || !sha256) return;
  return {
    kind: "file",
    path,
    sha256,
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
  )
    return;
  const path = link.searchParams.get("path");
  const sha256 = link.searchParams.get("sha256");
  const start = link.searchParams.get("start");
  const end = link.searchParams.get("end");
  const sessionId = link.searchParams.get("session") || undefined;
  if (
    !path ||
    !/^(?:\/|[a-z]:[/\\]|\\\\)/i.test(path) ||
    path.includes("\0") ||
    !sha256 ||
    !/^[a-f0-9]{64}$/u.test(sha256) ||
    !start ||
    !/^[1-9]\d*$/u.test(start) ||
    !end ||
    !/^[1-9]\d*$/u.test(end) ||
    link.searchParams.size !== (sessionId ? 5 : 4)
  )
    return;
  const startLine = Number(start);
  const endLine = Number(end);
  if (!Number.isSafeInteger(startLine) || !Number.isSafeInteger(endLine) || endLine < startLine)
    return;
  return { kind: "file", path, sha256, sessionId, startLine, endLine };
}
