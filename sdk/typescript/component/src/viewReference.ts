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
