/** Namespace shared by an installation's views, themes and other contributions. */
export const PACKAGE_ID_PREFIX = "package:";

/** The desktop host also registers this scheme and limits incoming links. */
export const installedViewProtocol = {
  scheme: "flame",
  authority: "view",
  maximumLength: 2048,
} as const;

/** Only the addressed component interprets the target. */
export interface InstalledViewTarget {
  view: string;
  target: string;
  source?: string;
}

/** A selection is shareable only when the receiving host can reopen the full address. */
export function installedViewReference(
  { view, target, source }: InstalledViewTarget,
  page?: URL,
): string | undefined {
  const { scheme, authority } = installedViewProtocol;
  const link = new URL(page ?? `${scheme}://${authority}`);
  const address = new URLSearchParams({ view, target });
  if (source !== undefined) address.set("source", source);
  link.search = address.toString();
  link.hash = "";
  if (readInstalledViewReference(link, page)) return link.href;
}

/** Native links work in either host. A web link must name the receiving page. */
export function readInstalledViewReference(
  link: URL,
  page?: URL,
): InstalledViewTarget | undefined {
  const { scheme, authority, maximumLength } = installedViewProtocol;
  if (
    link.href.length > maximumLength ||
    link.username ||
    link.password ||
    link.hash
  ) {
    return;
  }
  if (link.protocol === scheme + ":") {
    if (link.host !== authority || link.pathname) return;
  } else if (
    !page ||
    (link.protocol !== "https:" && link.protocol !== "http:") ||
    link.origin !== page.origin ||
    link.pathname !== page.pathname
  ) {
    return;
  }

  const address = link.searchParams;
  const view = address.get("view");
  const target = address.get("target");
  const source = address.get("source");
  if (
    view?.startsWith(PACKAGE_ID_PREFIX) &&
    target &&
    source !== "" &&
    address.size === (source ? 3 : 2)
  ) {
    return source ? { view, target, source } : { view, target };
  }
}

const sourcePrefix = "Source: ";
const maximumSourceLength = 16_384;

/** Attach the address of the material quoted by the composer. */
export function withReferenceSource(text: string, href: string): string {
  return `${sourcePrefix}${href}\n${text}`;
}

/** Extract the first-line address before the host resolves the kind of material. */
export function readReferenceSource(text: string) {
  const end = text.indexOf("\n");
  if (
    !text.startsWith(sourcePrefix) ||
    end === -1 ||
    end - sourcePrefix.length > maximumSourceLength
  ) {
    return;
  }
  const link = URL.parse(text.slice(sourcePrefix.length, end));
  if (link) return { link, text: text.slice(end + 1) };
}

/** Marks the text as code for the model, below the place that it comes from. */
export function codeReference(text: string, origin?: string): string {
  let fence = "```";
  for (const [ticks] of text.matchAll(/`+/g)) {
    if (ticks.length >= fence.length) fence = ticks + "`";
  }
  const block = [fence, text, fence].join("\n");
  return origin ? `\`${origin}\`\n${block}` : block;
}

const markedCode = /^(?:`([^`\n]+)`\n)?(`{3,})\n([\s\S]*)\n\2$/u;

/** Takes the marks of codeReference off again. */
export function readCodeReference(text: string) {
  const code = markedCode.exec(text);
  if (code) return { origin: code[1], text: code[3]! };
}
