import * as stylex from "@stylexjs/stylex";
import { LiteralBlock, LiteralChange, vocab } from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import type { Translate } from "@/lib/i18n/index";

export function changeLabels(t: Translate) {
  return {
    original: t("approval.edit.before"),
    revised: t("approval.edit.after"),
    empty: t("approval.edit.empty"),
  };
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
  if (name === "apply_patch" && typeof args.patch === "string" && Object.keys(args).length === 1) {
    return <LiteralBlock diff text={args.patch} label={t("approval.args.original")} />;
  }
  if (
    name !== "edit" ||
    typeof args.path !== "string" ||
    !Object.keys(args).every((key) =>
      ["path", "old_string", "new_string", "replace_all"].includes(key),
    )
  ) {
    return;
  }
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
