import { type RefObject, useRef } from "react";
import { Metadata, RecordBody, RecordGroup, Toolbar } from "@flame/ui";
import { failureText, type Translate } from "@flame/component-sdk";
import { MemoryAction } from "./MemoryAction";
import { type Feedback, type Scope } from "./types";
export function MemoryFeedback({
  feedback,
  original,
  pending,
  reconcile,
  result: destination,
  canRestoreFocus,
  scopeLabel,
  t,
}: {
  feedback?: Feedback;
  original?: string;
  pending: boolean;
  reconcile?: () => void;
  result?: RefObject<HTMLElement | null>;
  canRestoreFocus(): boolean;
  scopeLabel(scope: Scope): string;
  t: Translate;
}) {
  const own = useRef<HTMLElement>(null);
  const result = destination ?? own;
  if (!feedback && !original && !destination) return null;
  const detail =
    feedback?.failure &&
    failureText(
      feedback.failure.cause,
      t(`error.${feedback.failure.fallback}`),
    );
  const key = original && (
    <Metadata>{t("feedback.original", { key: original })}</Metadata>
  );
  return (
    // A caller-owned destination sits outside any form, so this group is its reading unit.
    // Until it has something to say, it must not space out the page.
    <RecordGroup
      data-focus-unit={destination ? "" : undefined}
      style={feedback || original ? undefined : { position: "absolute" }}
    >
      <RecordGroup
        ref={result}
        tabIndex={-1}
        role={feedback?.state === "refused" ? "alert" : "status"}
      >
        {feedback && (
          <RecordBody>
            {t(`feedback.${feedback.state}`, {
              label: !feedback.intent
                ? t("feedback.original.label")
                : feedback.intent.action === "add"
                  ? t(`command.add.${scopeLabel(feedback.intent.scope)}`)
                  : t(`command.${feedback.intent.action}`),
            })}
          </RecordBody>
        )}
        {detail && <RecordBody>{detail}</RecordBody>}
      </RecordGroup>
      {original && reconcile ? (
        <Toolbar label={t("feedback.original.label")}>
          {key}
          <MemoryAction
            canRestoreFocus={canRestoreFocus}
            result={result}
            isPending={pending}
            onClick={reconcile}
          >
            {t("feedback.check")}
          </MemoryAction>
        </Toolbar>
      ) : (
        key
      )}
    </RecordGroup>
  );
}
