/** The shortest beginning of each ID that no other one shares. */
export function distinctIdPrefixes(
  ids: Iterable<string>,
): ReadonlyMap<string, string> {
  const codes = new Map<string, string>();
  for (const group of Map.groupBy(new Set(ids), (id) =>
    id.slice(0, 7),
  ).values()) {
    let length = 7;
    while (
      new Set(group.map((id) => id.slice(0, length))).size < group.length
    ) {
      length++;
    }
    for (const id of group) {
      codes.set(id, id.slice(0, length));
    }
  }
  return codes;
}

/** The shortest end of each path that no other one shares. */
export function distinctPathSuffixes(
  paths: Iterable<string>,
): ReadonlyMap<string, string> {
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
