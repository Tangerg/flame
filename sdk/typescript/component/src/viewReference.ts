export const installedViewProtocol = {
  scheme: "flame",
  authority: "view",
  viewPrefix: "package:",
  maximumLength: 2048,
} as const;

export function installedViewReference(view: string, target: string): string {
  const { scheme, authority } = installedViewProtocol;
  return `${scheme}://${authority}?${new URLSearchParams({ view, target })}`;
}

export interface InstalledViewTarget {
  view: string;
  target: string;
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
  )
    return;
  const link = URL.parse(text.slice(sourcePrefix.length, end));
  if (link) return { link, text: text.slice(end + 1) };
}

export function readViewSource(link: URL, current: URL): InstalledViewTarget | undefined {
  const target = readInstalledViewReference(link);
  if (target) return target;
  if (
    (link.protocol === "https:" || link.protocol === "http:") &&
    link.origin === current.origin &&
    link.pathname === current.pathname &&
    !link.username &&
    !link.password &&
    !link.hash &&
    link.searchParams.size === 2
  ) {
    const view = link.searchParams.get("view");
    const object = link.searchParams.get("target");
    if (
      view?.startsWith(installedViewProtocol.viewPrefix) &&
      object &&
      link.href.length <= installedViewProtocol.maximumLength
    )
      return { view, target: object };
  }
}

export function readInstalledViewReference(
  link: URL,
): InstalledViewTarget | undefined {
  const { scheme, authority, viewPrefix, maximumLength } =
    installedViewProtocol;
  if (
    link.href.length > maximumLength ||
    link.protocol !== scheme + ":" ||
    link.host !== authority ||
    link.username ||
    link.password ||
    link.pathname ||
    link.hash ||
    link.searchParams.size !== 2
  )
    return;
  const view = link.searchParams.get("view");
  const target = link.searchParams.get("target");
  if (view?.startsWith(viewPrefix) && target) return { view, target };
}
