import * as stylex from "@stylexjs/stylex";
import { Fragment } from "react";
import { ScrollFrame, vocab } from "@flame/ui";
import { color, face, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { useT, type Translate } from "@/lib/i18n/index";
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
  change: {
    overflow: "clip",
    borderRadius: radius.sm,
    fontVariantLigatures: "none",
    backgroundColor: surface.surfaceTertiary,
    margin: 0,
  },
  line: { display: "flex" },
  sign: { width: "2.5em", textAlign: "center", paddingBlockStart: space.s1_5 },
  pane: {
    display: "flex",
    flex: 1,
    minWidth: 0,
    maxHeight: `calc(8lh + 2 * ${space.s1_5})`,
    margin: 0,
  },
  value: { paddingInline: space.s3, paddingBlock: space.s1_5 },
  removed: { backgroundColor: surface.dangerSoft, color: color.dangerSoftForeground },
  added: { backgroundColor: surface.successSoft, color: color.successSoftForeground },
  editText: { margin: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

function ChangeLine({ text, added = false }: { text: string; added?: boolean }) {
  const t = useT();
  const label = t(added ? "approval.edit.after" : "approval.edit.before");
  const { props, vertical } = useScrollReach();
  return (
    <div {...stylex.props(styles.line)}>
      <dt {...stylex.props(styles.sign, added ? styles.added : styles.removed)}>
        <span className="sr-only">{label}</span>
        <span aria-hidden="true">{added ? "+" : "−"}</span>
      </dt>
      <dd {...stylex.props(styles.pane)}>
        <ScrollFrame
          {...props}
          role={vertical ? "region" : undefined}
          aria-label={vertical ? label : undefined}
        >
          <div data-copyable="" {...stylex.props(styles.editText, styles.value, vocab.ink)}>
            {text || (
              <span {...stylex.props(face.text, typeStep.uiSm, vocab.muted)}>
                {t("approval.edit.empty")}
              </span>
            )}
          </div>
        </ScrollFrame>
      </dd>
    </div>
  );
}

export function Replacement({ before, after }: { before: string; after?: string }) {
  // A long original must never push the proposed command or edit below the fold.
  return (
    <dl dir="ltr" {...stylex.props(styles.change, face.mono, typeStep.code)}>
      <ChangeLine text={before} />
      {after !== undefined && <ChangeLine text={after} added />}
    </dl>
  );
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
      <Replacement before={change.before} after={change.after} />
      {change.all && (
        <div {...stylex.props(typeStep.uiSm, vocab.muted)}>{t("approval.edit.all")}</div>
      )}
    </>
  );
}
