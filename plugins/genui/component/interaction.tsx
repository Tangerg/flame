import {
  useLayoutEffect,
  useRef,
  useSyncExternalStore,
  type RefObject,
} from "react";
import { isJSONObject, prettyJSON, stringifyJSON } from "@frame/sdk/json";
import {
  codeLabels,
  failureText,
  ResultCheck,
  type Translate,
} from "@flame/component-sdk";
import {
  CodeBlock,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  Facts,
  handoffFocus,
  Notice,
  RecordBody,
  RecordGroup,
} from "@flame/ui";
import type { InteractionController } from "./interactionController";

export function InteractionFeedback({
  controller,
  trigger,
  t,
}: {
  controller: InteractionController;
  trigger?: RefObject<HTMLButtonElement | null>;
  t: Translate;
}) {
  const view = useSyncExternalStore(controller.subscribe, controller.snapshot);
  const result = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const button = trigger?.current;
    if (!button?.matches(":focus")) return;
    if (
      view.status === "sent" ||
      view.status === "completed" ||
      view.status === "retired"
    ) {
      handoffFocus(button, result.current);
    }
    result.current?.scrollIntoView({ block: "nearest" });
  }, [trigger, view.status]);
  return (
    <>
      {view.status !== "idle" && view.status !== "review" && (
        <RecordGroup
          ref={result}
          tabIndex={-1}
          style={{ minWidth: 0, maxWidth: "100%" }}
        >
          {view.status === "failed" ? (
            <Notice status="danger">
              {failureText(view.error, t, t("interaction.failed"))}
            </Notice>
          ) : view.status === "invalid" ? (
            <Notice status="warning">{t(`interaction.${view.reason}`)}</Notice>
          ) : view.status === "retired" ? (
            <Notice status="warning">{t("common.resultExpired")}</Notice>
          ) : view.status === "unknown" || view.status === "checking" ? (
            (view.status === "checking"
              ? [view.recovery]
              : view.recoveries
            ).map(({ key, label, error }) => (
              <ResultCheck
                key={key}
                t={t}
                title={label}
                unconfirmed={
                  label ? undefined : t("interaction.awaitingMessage")
                }
                error={error}
                check={() => void controller.recover(key)}
                checking={view.status === "checking"}
                finalFocus={result}
              />
            ))
          ) : (
            <p role="status">{t(`interaction.${view.status}`)}</p>
          )}
        </RecordGroup>
      )}
      <DialogPresence>
        {view.status === "review" && (
          <InteractionConfirmation
            review={view.review}
            finalFocus={trigger}
            t={t}
          />
        )}
      </DialogPresence>
    </>
  );
}

type Review = Extract<
  ReturnType<InteractionController["snapshot"]>,
  { status: "review" }
>["review"];

function InteractionConfirmation({
  review,
  finalFocus,
  t,
}: {
  review: Review;
  finalFocus?: RefObject<HTMLButtonElement | null>;
  t: Translate;
}) {
  const command = "binding" in review;
  const fields = Object.entries(review.input);
  const flat =
    fields.length > 0 &&
    fields.every(([, value]) => !Array.isArray(value) && !isJSONObject(value));
  const exact = (command || fields.length > 0) && (
    <CodeBlock
      language="json"
      caption={t("interaction.input")}
      label={t("interaction.input")}
      labels={codeLabels(t)}
    >
      {prettyJSON(review.input)}
    </CodeBlock>
  );
  return (
    <ConfirmDialog
      open
      size="md"
      title={t(command ? "interaction.review" : "interaction.reviewMessage")}
      description={t(
        command
          ? "interaction.reviewDescription"
          : "interaction.messageDescription",
      )}
      confirmLabel={t(
        command ? "interaction.confirm" : "interaction.sendMessage",
      )}
      cancelLabel={t("common.cancel")}
      finalFocus={finalFocus}
      onConfirm={review.approve}
      onCancel={review.cancel}
    >
      {command ? (
        <>
          <RecordBody>{review.binding.source.contract}</RecordBody>
          <Facts
            layout="rows"
            values={[
              [
                t("interaction.installation"),
                review.binding.target.scope === "installation" &&
                review.binding.target.reference ===
                  review.binding.source.installationId
                  ? undefined
                  : review.binding.source.installationId,
              ],
              [t("interaction.method"), review.binding.operation],
              [
                t("interaction.target"),
                `${review.binding.target.scope}: ${review.binding.target.reference}`,
              ],
            ]}
          />
        </>
      ) : (
        <RecordBody>{review.message}</RecordBody>
      )}
      {flat ? (
        <Facts
          layout="rows"
          values={fields.map(([name, value]) => [
            name,
            <code>{stringifyJSON(value)}</code>,
          ])}
        />
      ) : (
        exact
      )}
      {(flat || command) && (
        <Disclosure summary={t("common.technicalDetails")}>
          {command && (
            <Facts
              layout="rows"
              values={[
                [t("interaction.release"), review.binding.source.release],
                [
                  t("interaction.contribution"),
                  review.binding.source.contributionId,
                ],
                [t("interaction.digest"), review.binding.source.contractDigest],
              ]}
            />
          )}
          {flat && exact}
        </Disclosure>
      )}
    </ConfirmDialog>
  );
}
