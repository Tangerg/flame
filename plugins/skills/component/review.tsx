import { type Translate } from "@flame/component-sdk";
import {
  Button,
  RecordForm,
  FormSection,
  FormActions,
  Disclosure,
  Facts,
  RecordBody,
  RecordTitle,
} from "@flame/ui";
import { type SkillsState } from "./useSkills";

const reviewPresentation = {
  approve: { variant: "primary" },
  reject: { variant: "danger" },
} as const;

export function SkillReviewForm({
  t,
  ref,
  review,
  workspacePath,
  busy,
  disabled,
  onCancel,
  onConfirm,
}: {
  t: Translate;
  ref: SkillsState["reviewElement"];
  review: NonNullable<SkillsState["review"]>;
  workspacePath: string;
  busy: boolean;
  disabled: boolean;
  onCancel(): void;
  onConfirm(): void;
}) {
  return (
    <RecordForm ref={ref} aria-label={t("review.label")} data-focus-unit="">
      <RecordTitle>
        {t(`review.title.${review.decision}`, {
          name: review.proposal.name,
        })}
      </RecordTitle>
      <FormSection title={t("review.proposed")}>
        <RecordBody>{review.proposal.description}</RecordBody>
        <RecordBody>{review.proposal.instructions}</RecordBody>
      </FormSection>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("review.target")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Facts
              values={[
                [t("fact.workspace"), workspacePath],
                [t("fact.scope"), t(`scope.${review.proposal.scope}`)],
                [t("fact.revision"), review.proposal.version],
                ["SHA-256", review.proposal.digest],
                [t("fact.installation"), review.proposal.author.installationId],
                [t("fact.release"), review.proposal.author.release],
              ]}
            />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      <FormActions label={t("review.confirmation")}>
        <Button variant="ghost" disabled={busy} autoFocus onClick={onCancel}>
          {t("cancel")}
        </Button>
        <Button
          {...reviewPresentation[review.decision]}
          disabled={disabled}
          onClick={onConfirm}
        >
          {t(`confirm.${review.decision}`)}
        </Button>
      </FormActions>
    </RecordForm>
  );
}
