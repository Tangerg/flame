import type { ReactNode, Ref } from "react";
import {
  useRuntimeSnapshot,
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  Disclosure,
  DocumentBody,
  Facts,
  Link,
  Notice,
  RecordBody,
  RecordMeta,
  type Fact,
} from "@flame/ui";
import type { Skill, SkillProposal } from "@flame/runtime-client/wire";

interface TextProps {
  /** The part that is copied as a whole. */
  instructionsRef: Ref<HTMLElement>;
  t: Translate;
}

/** What an agent is told, and where it comes from. */
function SkillText({
  name,
  description,
  instructions,
  meta,
  facts,
  instructionsRef,
  t,
}: TextProps & {
  name: string;
  description: string;
  instructions: string;
  meta: ReactNode;
  facts: readonly Fact[];
}) {
  return (
    <>
      <div>
        <RecordBody>{description}</RecordBody>
        <RecordMeta>{meta}</RecordMeta>
      </div>
      <section
        ref={instructionsRef}
        aria-label={t("instructions.for", { name })}
      >
        <DocumentBody>
          <RecordBody>{instructions}</RecordBody>
        </DocumentBody>
      </section>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("common.technicalDetails")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Facts values={facts} />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </>
  );
}

export function SkillDocument({
  context,
  skill,
  t,
  ...text
}: TextProps & { context: WorkbenchContext; skill: Skill }) {
  // The list follows the file; its next version is read here once it is listed.
  const { value, error, loading, reload } = useRuntimeSnapshot(
    context,
    [],
    (signal) =>
      context.runtime.skills.get(
        {
          skillId: skill.id,
          version: skill.version,
          // Only a folder has Skills to open.
          workspaceId: context.workspace!.workspaceId,
        },
        signal,
      ),
    skill.version,
  );
  return (
    <>
      {error ? (
        <Notice
          status="danger"
          title={t(value ? "common.outOfDate" : "document.failed")}
          action={{
            label: t("common.retry"),
            onClick: reload,
            isPending: loading,
          }}
        >
          {error}
        </Notice>
      ) : (
        !value && <p role="status">{t("common.loading")}</p>
      )}
      {value && (
        <SkillText
          {...value}
          {...text}
          t={t}
          meta={t(`scope.${value.scope}`)}
          facts={[
            [t("fact.path"), value.path],
            [t("fact.revision"), value.version],
            [t("fact.installation"), value.release?.installationId],
            [t("fact.release"), value.release?.release],
          ]}
        />
      )}
    </>
  );
}

export function ProposalDocument({
  context,
  proposal,
  t,
  ...text
}: TextProps & { context: WorkbenchContext; proposal: SkillProposal }) {
  const { open, failure } = useSessionOpener(context, t);
  const { sourceSessionId } = proposal;
  return (
    <>
      {failure && <Notice status="warning">{failure.text}</Notice>}
      <SkillText
        {...proposal}
        {...text}
        t={t}
        meta={
          <>
            <span>{t(`scope.${proposal.scope}`)}</span>
            {proposal.revises && <span>{t("proposal.revises")}</span>}
            <span>{t(`origin.${proposal.origin}`)}</span>
            {sourceSessionId && open && (
              <Link
                render={<button type="button" />}
                onClick={() => open(sourceSessionId)}
              >
                {t("common.openSession")}
                <Link.Icon />
              </Link>
            )}
          </>
        }
        facts={[
          [t("fact.folder"), context.workspace?.hostPath],
          [t("fact.revision"), proposal.version],
          ["SHA-256", proposal.digest],
          [t("fact.installation"), proposal.author.installationId],
        ]}
      />
    </>
  );
}
