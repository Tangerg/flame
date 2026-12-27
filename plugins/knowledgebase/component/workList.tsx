import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { FileCheck } from "@flame/icons/react";
import {
  EmptyState,
  Notice,
  PanelSection,
  RecordButton,
  RecordGroup,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import { recordKey, type Opened } from "./address";
import { NoMatch } from "./noMatch";
import type { Claim, Work } from "./operations";
import { workProblems } from "./problems";
import { refusalText } from "./refusals";
import { contains } from "./search";

function WorkRow({
  work,
  claims,
  onOpen,
  t,
}: {
  work: Work;
  claims: readonly Claim[];
  onOpen(opened: Opened, row: HTMLElement): void;
  t: Translate;
}) {
  const { id, title, method, evidence } = work;
  const problems = title ? workProblems(work, claims) : ["work.withheld.why"];
  return (
    <RecordButton
      recordId={recordKey("works", id)}
      onClick={({ currentTarget }) =>
        onOpen({ part: "works", id }, currentTarget)
      }
    >
      <RecordSummary
        title={title || t("work.withheld")}
        description={
          <RecordMeta>
            {title && <span>{evidence?.title ?? method?.name}</span>}
            {problems.map((problem) => (
              <RecordMeta key={problem} tone="warning">
                {t(problem)}
              </RecordMeta>
            ))}
          </RecordMeta>
        }
      />
    </RecordButton>
  );
}

export function WorkList({
  works,
  claims,
  unread,
  search,
  addButton,
  onOpen,
  onReload,
  isReloading,
  onClear,
  t,
}: {
  works: readonly Work[];
  claims: readonly Claim[];
  /** Why the others could not be read. */
  unread: readonly unknown[];
  search: string;
  addButton: ReactNode;
  onOpen(opened: Opened, row: HTMLElement): void;
  onReload(): void;
  isReloading: boolean;
  onClear(): void;
  t: Translate;
}) {
  if (works.length === 0 && unread.length === 0)
    return (
      <EmptyState
        icon={FileCheck}
        title={t("works.none")}
        sub={t("works.noneHint")}
        action={addButton}
      />
    );
  const shown = works.filter(({ title, method, evidence }) =>
    contains(`${title} ${evidence?.title ?? ""} ${method?.name ?? ""}`, search),
  );
  const { current = [], recheck = [] } = Object.groupBy(
    shown,
    ({ state }) => state,
  );
  const rows = (listed: readonly Work[]) => (
    <RecordGroup variant="list">
      {listed.map((work) => (
        <WorkRow
          key={work.id}
          work={work}
          claims={claims}
          onOpen={onOpen}
          t={t}
        />
      ))}
    </RecordGroup>
  );
  return (
    <>
      {unread.length > 0 && (
        <Notice
          status="danger"
          title={t("works.unread", { count: unread.length })}
          action={{
            label: t("common.retry"),
            onClick: onReload,
            isPending: isReloading,
          }}
        >
          {refusalText(unread[0], t)}
        </Notice>
      )}
      {recheck.length > 0 && (
        <PanelSection title={t("attention")}>{rows(recheck)}</PanelSection>
      )}
      {current.length > 0 &&
        (recheck.length > 0 ? (
          <PanelSection title={t("works.current")}>
            {rows(current)}
          </PanelSection>
        ) : (
          rows(current)
        ))}
      {works.length > 0 && shown.length === 0 && (
        <NoMatch
          icon={FileCheck}
          title={t("works.noMatch")}
          onClear={onClear}
          t={t}
        />
      )}
    </>
  );
}
