import { useState, type ReactNode, type Ref } from "react";
import {
  SnapshotStatus,
  useRuntimeSnapshot,
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  Disclosure,
  Facts,
  Link,
  Markdown,
  Notice,
  PanelSection,
  RecordBody,
  RecordMeta,
  SegmentedControl,
  type Fact,
} from "@flame/ui";
import type { Skill, SkillProposal } from "@flame/runtime-client/wire";

type View = "formatted" | "source";

interface TextProps {
  /** The part that is copied as a whole. */
  instructionsRef: Ref<HTMLDivElement>;
  t: Translate;
}

/** What an agent is told, and where it comes from. */
function SkillText({
  name,
  description,
  instructions,
  meta,
  facts,
  shownAs,
  instructionsRef,
  t,
}: TextProps & {
  name: string;
  description: string;
  instructions: string;
  meta: ReactNode;
  facts: readonly Fact[];
  shownAs: View;
}) {
  const [view, setView] = useState(shownAs);
  return (
    <>
      <div>
        <RecordBody>{description}</RecordBody>
        <RecordMeta>{meta}</RecordMeta>
      </div>
      <PanelSection
        title={t("instructions")}
        actions={
          <SegmentedControl
            size="sm"
            aria-label={t("instructions.for", { name })}
            value={view}
            onValueChange={setView}
          >
            {(["formatted", "source"] as const).map((value) => (
              <SegmentedControl.Item key={value} value={value}>
                {t(`instructions.${value}`)}
              </SegmentedControl.Item>
            ))}
          </SegmentedControl>
        }
      >
        <div ref={instructionsRef}>
          {view === "source" ? (
            <RecordBody>
              <code>{instructions}</code>
            </RecordBody>
          ) : (
            <Markdown>{instructions}</Markdown>
          )}
        </div>
      </PanelSection>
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
  const reading = useRuntimeSnapshot(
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
  const { value } = reading;
  return (
    <>
      <SnapshotStatus snapshot={reading} failed={t("document.failed")} t={t} />
      {value && (
        <SkillText
          {...value}
          {...text}
          t={t}
          shownAs="formatted"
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
        // Whoever approves it has to see all of it. A layout leaves parts out.
        shownAs="source"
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
