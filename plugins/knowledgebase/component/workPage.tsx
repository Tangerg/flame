import {
  contributionTopic,
  SnapshotStatus,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Link, FileCheck, Quote as QuoteIcon } from "@flame/icons/react";
import {
  CopyMenu,
  Button,
  EmptyState,
  Metadata,
  Notice,
  PanelSection,
  MoreMenu,
  RecordActions,
  RecordBody,
  RecordButton,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import type { Opened } from "./address";
import type { Claim, Operations, Work } from "./operations";
import { claimProblem, newerDocument } from "./problems";
import { refusalCode, refusalText } from "./refusals";
import type { Task } from "./tasks";

type Artifact = NonNullable<Work["artifact"]>;

export function WorkPage({
  context,
  operations,
  project,
  id,
  revision,
  listed,
  claims,
  onNewest,
  onOpen,
  onTask,
  onDocument,
  onQuote,
  linkTo,
  t,
}: {
  context: WorkbenchContext;
  operations: Operations;
  project: string;
  id: string;
  /** Absent for whichever version is the newest one. */
  revision: number | undefined;
  /** The newest version, as far as the list could read it. */
  listed: Work | undefined;
  claims: readonly Claim[];
  onNewest(): void;
  onOpen(opened: Opened): void;
  onTask(task: Task, opener: HTMLElement): void;
  onDocument?(artifact: Artifact, opener: HTMLElement): void;
  onQuote?(work: Work): void;
  linkTo?(opened: Opened): string;
  t: Translate;
}) {
  const isEarlier = revision !== undefined && revision !== listed?.revision;
  const reading = useRuntimeSnapshot(
    context,
    [contributionTopic(context)],
    async (signal) =>
      isEarlier
        ? operations.ask("work", { project, id, revision }, signal)
        : undefined,
    { subject: String(isEarlier && revision) },
  );
  const work = isEarlier ? reading.value : listed;
  if (isEarlier ? refusalCode(reading.error) === "not_found" : !listed) {
    return <EmptyState icon={FileCheck} title={t("work.gone")} />;
  }
  if (!work) {
    return (
      <SnapshotStatus
        snapshot={reading}
        failed={t("work.failed")}
        explain={refusalText}
        t={t}
      />
    );
  }
  const { title, artifact, evidence, method, state } = work;
  const newer = newerDocument(work);
  return (
    <>
      <RecordActions>
        {!isEarlier && (
          <Button
            variant="tertiary"
            size="sm"
            onClick={(event) =>
              onTask({ kind: "accept", work }, event.currentTarget)
            }
          >
            {t("work.renew")}
          </Button>
        )}
        <MoreMenu label={t("more")}>
          {onQuote && title && (
            <MoreMenu.Item
              icon={QuoteIcon}
              label={t("quote")}
              onClick={() => onQuote(work)}
            />
          )}
          {linkTo && (
            <CopyMenu.Item
              icon={Link}
              label={t("link.copy")}
              material={linkTo({ part: "works", id, revision: work.revision })}
            />
          )}
        </MoreMenu>
      </RecordActions>
      {isEarlier ? (
        <Notice
          status="warning"
          action={{ label: t("version.showNewest"), onClick: onNewest }}
        >
          {t("version.old")}
        </Notice>
      ) : (
        state === "recheck" && (
          <Notice status="warning">
            {t(title ? "work.recheck.hint" : "work.withheld.hint")}
          </Notice>
        )
      )}
      {title && (
        <PanelSection
          title={t("document")}
          actions={
            newer &&
            onDocument && (
              <Button
                variant="tertiary"
                size="sm"
                onClick={(event) =>
                  onDocument(
                    { ...artifact!, revision: newer },
                    event.currentTarget,
                  )
                }
              >
                {t("work.document.newest")}
              </Button>
            )
          }
        >
          {artifact && evidence ? (
            <RecordGroup variant="list">
              <RecordButton
                disabled={!onDocument}
                onClick={(event) => onDocument?.(artifact, event.currentTarget)}
              >
                <RecordSummary
                  title={evidence.title}
                  description={
                    newer && (
                      <RecordMeta tone="warning">
                        {t("work.document.newer")}
                      </RecordMeta>
                    )
                  }
                />
              </RecordButton>
            </RecordGroup>
          ) : (
            <Metadata>{t("work.document.gone")}</Metadata>
          )}
        </PanelSection>
      )}
      <PanelSection title={t("part.claims")}>
        <RecordGroup variant="list">
          {work.claims.map((claim) => {
            const problem = claimProblem(claim, claims);
            return (
              <RecordButton
                key={claim.id}
                onClick={() =>
                  onOpen({
                    part: "claims",
                    id: claim.id,
                    revision: claim.revision,
                  })
                }
              >
                <RecordSummary
                  title={
                    claim.statement ? (
                      <RecordExcerpt>{claim.statement}</RecordExcerpt>
                    ) : (
                      t("claim.withheld")
                    )
                  }
                  description={
                    problem && (
                      <RecordMeta tone="warning">{t(problem)}</RecordMeta>
                    )
                  }
                />
              </RecordButton>
            );
          })}
        </RecordGroup>
      </PanelSection>
      {method && (
        <PanelSection
          title={t("work.method", { name: method.name })}
          actions={
            <Button
              variant="tertiary"
              size="sm"
              onClick={(event) =>
                onTask({ kind: "accept", method }, event.currentTarget)
              }
            >
              {t("work.method.reuse")}
            </Button>
          }
        >
          <RecordBody>{method.instructions}</RecordBody>
        </PanelSection>
      )}
    </>
  );
}
