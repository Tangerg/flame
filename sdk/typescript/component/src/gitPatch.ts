export function splitGitFilePatches(patch: string): string[] {
  // Git file headers follow LF. Other line separators may be part of a source line.
  return patch === "" ? [] : patch.split(/(?<=\n)(?=diff --git )/);
}
