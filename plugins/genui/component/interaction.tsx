import { useSyncExternalStore } from "react";
import { isJSONObject, prettyJSON, stringifyJSON } from "@frame/sdk/json";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  CodeBlock,
  Disclosure,
  Facts,
  Metadata,
  RecordGroup,
  RecordBody,
  Modal,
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
        <p role="alert">{failureText(view.error, t("interaction.failed"))}</p>
      )}
      {view.status === "unknown" && (
        <RecordGroup>
          <p role="alert">{t("interaction.unknown")}</p>
          {view.recoveries.map(({ key, label }) => (
            <div key={key}>
              <Metadata>
                {label ?? t("interaction.sendMessage")} · {key}
              </Metadata>
              <Button
                onClick={() => void controller.recover(key)}
                variant="ghost"
              >
                {t("interaction.recover")}
              </Button>
            </div>
          ))}
        </RecordGroup>
      )}
      {view.status === "review" && (
        <InteractionConfirmation review={view.review} t={t} />
      )}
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
      labels={{
        copy: t("code.copy"),
        wrap: t("code.wrap"),
        unwrap: t("code.unwrap"),
      }}
    >
      {prettyJSON(review.input)}
    </CodeBlock>
  );
  return (
    <Modal
      open
      onOpenChange={(open) => {
        if (!open) review.cancel();
      }}
    >
      <Modal.Backdrop>
        <Modal.Container>
          <Modal.Dialog>
            <Modal.CloseTrigger aria-label={t("interaction.cancel")} />
            <Modal.Header>
              <Modal.Heading>
                {command
                  ? t("interaction.review")
                  : t("interaction.reviewMessage")}
              </Modal.Heading>
            </Modal.Header>
            <Modal.Body>
              <Modal.Description>
                {command
                  ? t("interaction.reviewDescription")
                  : t("interaction.messageDescription")}
              </Modal.Description>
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
                      {t("interaction.details")}
                      <Disclosure.Indicator />
                    </Disclosure.Trigger>
                  </Disclosure.Heading>
                  <Disclosure.Content>
                    <Disclosure.Body>
                      {command && (
                        <Facts
                          layout="rows"
                          values={[
                            [
                              t("interaction.release"),
                              review.binding.source.release,
                            ],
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
            </Modal.Body>
            <Modal.Footer>
              <Button onClick={review.cancel} variant="secondary">
                {t("interaction.cancel")}
              </Button>
              <Button variant="primary" onClick={review.approve}>
                {command
                  ? t("interaction.confirm")
                  : t("interaction.sendMessage")}
              </Button>
            </Modal.Footer>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
