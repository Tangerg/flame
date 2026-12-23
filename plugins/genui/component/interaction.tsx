import { useSyncExternalStore } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  CodeBlock,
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
      {view.status === "running" && (
        <p role="status" aria-live="polite">
          {t("interaction.running")}
        </p>
      )}
      {view.status === "failed" && (
        <p role="alert">{failureText(view.error, t("interaction.failed"))}</p>
      )}
      {view.status === "complete" && (
        <p role="status" aria-live="polite">
          {t("interaction.complete")}
        </p>
      )}
      {view.status === "unknown" && (
        <RecordGroup>
          <p role="alert">{t("interaction.unknown")}</p>
          {view.recoveries.map(({ key, label }) => (
            <div key={key}>
              <Metadata>
                {label} · {key}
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
                  <RecordBody>
                    {review.binding.source.contract} ·{" "}
                    {review.binding.source.release}
                  </RecordBody>
                  <Facts
                    values={[
                      [
                        t("interaction.installation"),
                        review.binding.source.installationId,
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
                {review.input}
              </CodeBlock>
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
