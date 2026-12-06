export function workspaceLabels(paths: Iterable<string>): ReadonlyMap<string, string> {
  const frequency = new Map<string, number>();
  const suffixes = new Map<string, string[]>();

  for (const path of new Set(paths)) {
    const slashed = path.startsWith("/") ? path : path.replaceAll("\\", "/");
    const parts = slashed.split("/").filter(Boolean);
    const candidates: string[] = [];
    let suffix = "";
    for (const part of parts.reverse()) {
      suffix = suffix ? `${part}/${suffix}` : part;
      candidates.push(suffix);
      frequency.set(suffix, (frequency.get(suffix) ?? 0) + 1);
    }
    suffixes.set(path, candidates);
  }

  return new Map(
    [...suffixes].map(([path, candidates]) => [
      path,
      candidates.find((suffix) => frequency.get(suffix) === 1) ?? path,
    ]),
  );
}
