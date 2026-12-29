import { useState } from "react";
import { createTranslator } from "@flame/component-sdk";
import { InlineLiteral, LiteralBlock, LiteralChange, Notice, RecordBody } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const path = "notes/observations/estuary/east-bank/2026-05/field-notes.md";
const command = `git diff --word-diff=plain --  "${path}"`;
const output = Array.from({ length: 18 }, (_, i) => `${path}:${i + 1}  [${(i + 1) * 25}ms]`).join(
  "\n",
);

export function InlineLiteralExample({ locale, variant }: LabExampleProps) {
  const t = createTranslator({}, locale);
  if (variant === views.inline.id) {
    return (
      <RecordBody>
        {foundationMessages[locale].runCommand} <InlineLiteral>git status --short</InlineLiteral>
      </RecordBody>
    );
  }
  return (
    <InlineLiteral copy={{ label: t("common.copyCode"), copiedLabel: t("common.copied") }}>
      {variant === views.wrapped.id ? command : "rgb(44, 81, 92)"}
    </InlineLiteral>
  );
}

export function LiteralBlockExample({ locale, variant, observe }: LabExampleProps) {
  const t = createTranslator({}, locale);
  const copy = foundationMessages[locale];
  const [retried, setRetried] = useState(false);
  if (variant === views.retry.id) {
    return (
      <section tabIndex={-1} aria-label={copy.readerTitle}>
        {retried ? (
          <RecordBody>{copy.readerBody}</RecordBody>
        ) : (
          <Notice
            status="danger"
            title={copy.literalFailure}
            action={{
              label: copy.retryRead,
              onClick: () => {
                setRetried(true);
                observe("retry", true);
              },
            }}
          >
            <LiteralBlock label={copy.diagnostics} text={`ENOENT  ${path}`} />
          </Notice>
        )}
      </section>
    );
  }

  const wrapped = variant === views.wrapped.id;
  return (
    <LiteralBlock
      label={wrapped ? copy.diagnostics : copy.literalCommand}
      text={wrapped ? output : variant === views.unwrapped.id ? command : "git status --short"}
      wrap={wrapped}
      copy={{ label: t("common.copyCode"), copiedLabel: t("common.copied") }}
    />
  );
}

export function LiteralChangeExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const long = variant === views.long.id;
  const original = long ? output : 'const start = "05:45";';
  const revised =
    variant === views.originalOnly.id
      ? undefined
      : variant === views.cleared.id
        ? ""
        : long
          ? output.replaceAll("east-bank", "west-bank")
          : 'const start = "06:30";';
  return (
    <LiteralChange
      original={original}
      revised={revised}
      labels={{ original: copy.editOriginal, revised: copy.editRevised, empty: copy.literalEmpty }}
    />
  );
}
