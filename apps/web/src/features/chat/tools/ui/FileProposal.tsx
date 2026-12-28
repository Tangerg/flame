import * as stylex from "@stylexjs/stylex";
import { Fragment } from "react";
import { LiteralChange, ScrollFrame, vocab } from "@flame/ui";
import { color, face, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import type { Translate } from "@/lib/i18n/index";
import { useScrollReach } from "@/ui/atoms/use-scroll-reach";

const styles = stylex.create({
  frame: {
    display: "flex",
    minWidth: 0,
    maxHeight: `calc(12lh + 2 * ${space.s2})`,
    overflow: "clip",
    borderRadius: radius.sm,
    backgroundColor: surface.surfaceSecondary,
    color: color.foreground,
  },
  patch: {
    display: "block",
    whiteSpace: "pre",
    minWidth: "100%",
    width: "max-content",
    paddingBlock: space.s2,
    fontFamily: "inherit",
    fontVariantLigatures: "none",
  },
  lines: { display: "inline-block", width: "100%", verticalAlign: "top", paddingInline: space.s3 },
  header: { color: color.muted },
  insertions: { backgroundColor: surface.successSoft },
  deletions: { backgroundColor: surface.dangerSoft },
});

export function changeLabels(t: Translate) {
  return {
    original: t("approval.edit.before"),
    revised: t("approval.edit.after"),
    empty: t("approval.edit.empty"),
  };
}

function lineTone(line: string, inHunk: boolean) {
  if (line.startsWith("@@") || line.startsWith("diff --git ")) return "header";
  if (inHunk && line.startsWith("+")) return "added";
  if (inHunk && line.startsWith("-")) return "removed";
  return "plain";
}

// Approval must show every byte of the proposal, including metadata and malformed hunks.
// Group adjacent lines so a pasted file doesn't need a DOM node for every line.
export function PatchSource({ patch, label }: { patch: string; label: string }) {
  const { props } = useScrollReach();
  const runs: { tone: ReturnType<typeof lineTone>; text: string }[] = [];
  // A literal change can itself start with --- or +++. Context counts on both sides.
  let remaining = 0;
  for (const line of patch.split(/(?<=\n)/)) {
    const header = /^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@/.exec(line);
    const kind = lineTone(line, remaining > 0);
    if (header) remaining = Number(header[1] ?? 1) + Number(header[2] ?? 1);
    else if (remaining > 0) {
      if (kind === "added" || kind === "removed") remaining--;
      else if (line.startsWith(" ")) remaining -= 2;
      else if (!line.startsWith("\\")) remaining = 0;
    }
    const last = runs.at(-1);
    if (last?.tone === kind) last.text += line;
    else runs.push({ tone: kind, text: line });
  }
  return (
    <div dir="ltr" {...stylex.props(styles.frame, face.mono, typeStep.code)}>
      <ScrollFrame {...props} aria-label={label} role={props.tabIndex === 0 ? "region" : undefined}>
        <code data-copyable="" {...stylex.props(styles.patch)}>
          {runs.map(({ tone, text }, index) => {
            const newline = text.endsWith("\n");
            return (
              <Fragment key={index}>
                <span
                  {...stylex.props(
                    styles.lines,
                    tone === "header" && styles.header,
                    tone === "added" && styles.insertions,
                    tone === "removed" && styles.deletions,
                  )}
                >
                  {newline ? text.slice(0, -1) : text}
                </span>
                {newline && "\n"}
              </Fragment>
            );
          })}
        </code>
      </ScrollFrame>
    </div>
  );
}

export function readReplacement(args: Record<string, unknown>) {
  return typeof args.old_string === "string" &&
    args.old_string &&
    typeof args.new_string === "string" &&
    (args.replace_all === undefined || typeof args.replace_all === "boolean")
    ? { before: args.old_string, after: args.new_string, all: args.replace_all === true }
    : undefined;
}

export function originalFileProposal(
  name: string | undefined,
  args: Record<string, unknown> | null | undefined,
  t: Translate,
) {
  if (!args) return;
  if (name === "apply_patch" && typeof args.patch === "string" && Object.keys(args).length === 1)
    return <PatchSource patch={args.patch} label={t("approval.args.original")} />;
  if (
    name !== "edit" ||
    typeof args.path !== "string" ||
    !Object.keys(args).every((key) =>
      ["path", "old_string", "new_string", "replace_all"].includes(key),
    )
  )
    return;
  const change = readReplacement(args);
  if (!change) return;
  return (
    <>
      <LiteralChange labels={changeLabels(t)} original={change.before} revised={change.after} />
      {change.all && (
        <div {...stylex.props(typeStep.uiSm, vocab.muted)}>{t("approval.edit.all")}</div>
      )}
    </>
  );
}
