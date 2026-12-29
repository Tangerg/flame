export const installedViewProtocol = {
  scheme: "flame",
  authority: "view",
  viewPrefix: "package:",
  maximumLength: 2048,
} as const;

export function installedViewReference(
  view: string,
  target: string,
  source?: string,
): string {
  const { scheme, authority } = installedViewProtocol;
  const address = new URLSearchParams({ view, target });
  if (source) address.set("source", source);
  return `${scheme}://${authority}?${address}`;
}

export interface InstalledViewTarget {
  view: string;
  target: string;
  source?: string;
}

const sourcePrefix = "Source: ";
const maximumSourceLength = 16_384;

export function withReferenceSource(text: string, href: string): string {
  return `${sourcePrefix}${href}\n${text}`;
}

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

export function readViewSource(
  link: URL,
  current: URL,
): InstalledViewTarget | undefined {
  const target = readInstalledViewReference(link);
  if (target) return target;
  if (
    (link.protocol === "https:" || link.protocol === "http:") &&
    link.origin === current.origin &&
    link.pathname === current.pathname &&
    !link.username &&
    !link.password &&
    !link.hash &&
    link.href.length <= installedViewProtocol.maximumLength
  ) {
    return readViewTarget(link.searchParams);
  }
}

export function readInstalledViewReference(
  link: URL,
): InstalledViewTarget | undefined {
  const { scheme, authority, maximumLength } = installedViewProtocol;
  if (
    link.href.length > maximumLength ||
    link.protocol !== scheme + ":" ||
    link.host !== authority ||
    link.username ||
    link.password ||
    link.pathname ||
    link.hash
  ) {
    return;
  }
  return readViewTarget(link.searchParams);
}

function readViewTarget(
  address: URLSearchParams,
): InstalledViewTarget | undefined {
  const view = address.get("view");
  const target = address.get("target");
  const source = address.get("source");
  if (
    view?.startsWith(installedViewProtocol.viewPrefix) &&
    target &&
    source !== "" &&
    address.size === (source ? 3 : 2)
  ) {
    return source ? { view, target, source } : { view, target };
  }
}
