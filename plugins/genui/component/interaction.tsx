import { useEffect, useState, useSyncExternalStore } from "react";
import { failureText, type CapturedProject, type Translate } from "@flame/component-sdk";
import {
  Button,
  CodeBlock,
  Disclosure,
  Facts,
  Metadata,
  ModalDialog,
  RecordGroup,
  RecordBody,
} from "@flame/ui";
import type { InteractionController } from "./interactionController";
import { describeCommand } from "./commandReview";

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
  const feedback = (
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
              <Button onClick={() => void controller.recover(key)}>
                {t("interaction.recover")}
              </Button>
            </div>
          ))}
        </RecordGroup>
      )}
      {view.status === "review" && (
        <CommandConfirmation review={view.review} t={t} />
      )}
    </>
  );
  return feedback;
}

type Review = Extract<ReturnType<InteractionController["snapshot"]>, { status: "review" }>["review"];

function CommandConfirmation({ review, t }: { review: Review; t: Translate }) {
  const presentation = describeCommand(review, t);
  const projectId = presentation.project;
  const [project, setProject] = useState<CapturedProject>();
  useEffect(() => {
    if (!projectId) return;
    const controller = new AbortController();
    void review.readProject(projectId, controller.signal).then(
      (value) => {
        if (!controller.signal.aborted && value.id === projectId) setProject(value);
      },
      () => {
        // The submitted ID remains visible if its optional display name cannot be read.
      },
    );
    return () => controller.abort();
  }, [projectId, review]);
  const details = (
    <>
      <Facts
        values={[
          [t("interaction.installation"), review.binding.installationId],
          [t("interaction.method"), review.binding.method],
          [t("interaction.target"), `${review.binding.target.scope}: ${review.binding.target.reference}`],
        ]}
      />
      <CodeBlock
        language="json"
        label={t("interaction.input")}
        labels={{
          copy: t("code.copy"),
          wrap: t("code.wrap"),
          unwrap: t("code.unwrap"),
        }}
      >
        {review.input}
      </CodeBlock>
    </>
  );
  return (
    <ModalDialog
      open
      title={presentation.action
        ? t("interaction.reviewAction", { action: presentation.action })
        : t("interaction.review")}
      description={t(presentation.action ? "interaction.reviewBusinessTarget" : "interaction.reviewDescription")}
      closeLabel={t("interaction.cancel")}
      onOpenChange={(open) => {
        if (!open) review.cancel();
      }}
      footer={
        <>
          <Button onClick={review.cancel}>{t("interaction.cancel")}</Button>
          <Button variant="primary" onClick={review.approve}>
            {presentation.action ?? t("interaction.confirm")}
          </Button>
        </>
      }
    >
      {presentation.facts && projectId ? (
        <>
          <Facts values={[
            [t("interaction.project"), (project?.id === projectId && project.name) || projectId],
            ...presentation.facts,
          ]} />
          <Disclosure title={t("interaction.details")}>{details}</Disclosure>
        </>
      ) : (
        <>
          {presentation.description && <RecordBody>{presentation.description}</RecordBody>}
          {details}
        </>
      )}
    </ModalDialog>
  );
}
