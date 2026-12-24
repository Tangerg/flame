import { useSyncExternalStore } from "react";
import { isJSONObject, prettyJSON, stringifyJSON } from "@frame/sdk/json";
import { codeLabels, failureText, type Translate } from "@flame/component-sdk";
import {
  CodeBlock,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  Facts,
  Notice,
  RecordBody,
} from "@flame/ui";
import type { InteractionController } from "./interactionController";

export function InteractionFeedback({
  controller,
  t,
}: {
  controller: InteractionController;
  t: Translate;
}) {
  const view = useSyncExternalStore(
    controller.subscribe,
    controller.snapshot,
    controller.snapshot,
  );
  return (
    <>
      {(view.status === "running" ||
        view.status === "unavailable" ||
        view.status === "received" ||
        view.status === "completed" ||
        view.status === "sent") && (
        <p role="status" aria-live="polite">
          {t(`interaction.${view.status}`)}
        </p>
      )}
      {view.status === "failed" && (
        <Notice status="danger">
          {failureText(view.error, t, t("interaction.failed"))}
        </Notice>
      )}
      {view.status === "unknown" &&
        view.recoveries.map(({ key, label }) => (
          <Notice
            key={key}
            status="warning"
            title={t("common.commandUnknown")}
            action={{
              label: t("common.checkResult"),
              onClick: () => void controller.recover(key),
            }}
          >
            {label ?? t("interaction.sendMessage")}
          </Notice>
        ))}
      <DialogPresence>
        {view.status === "review" && (
          <InteractionConfirmation review={view.review} t={t} />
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
  t,
}: {
  review: Review;
  t: Translate;
}) {
  const command = "binding" in review;
  const fields = isJSONObject(review.input) ? Object.entries(review.input) : [];
  const flat =
    fields.length > 0 &&
    fields.every(([, value]) => !Array.isArray(value) && !isJSONObject(value));
  const exact = (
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
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("common.technicalDetails")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              {command && (
                <Facts
                  layout="rows"
                  values={[
                    [t("interaction.release"), review.binding.source.release],
                    [
                      t("interaction.contribution"),
                      review.binding.source.contributionId,
                    ],
                    [
                      t("interaction.digest"),
                      review.binding.source.contractDigest,
                    ],
                  ]}
                />
              )}
              {flat && exact}
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      )}
    </ConfirmDialog>
  );
}
