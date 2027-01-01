import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { FileCheck } from "@flame/icons/react";
import {
  EmptyState,
  Notice,
  PanelSection,
  RecordEntry,
  RecordGroup,
  RecordMeta,
} from "@flame/ui";
import { recordKey, type Opened } from "./address";
import { NoMatch } from "./noMatch";
import type { ListedWork } from "./operations";
import { contains } from "./search";

function WorkRow({
  work,
  onOpen,
  t,
}: {
  work: ListedWork;
  onOpen(opened: Opened, row: HTMLElement): void;
  t: Translate;
}) {
  const { id, title, methodName, documentTitle, changes } = work;
  return (
    <RecordEntry
      recordId={recordKey("works", id)}
      onOpen={(opener) => onOpen({ part: "works", id }, opener)}
      title={title || t("work.withheld")}
      description={
        <RecordMeta>
          {title && <span>{documentTitle ?? methodName}</span>}
          {changes.map((change) => (
            <RecordMeta key={change} tone="warning">
              {t(
                change === "withheld"
                  ? "work.withheld.why"
                  : `work.changed.${change}`,
              )}
            </RecordMeta>
          ))}
        </RecordMeta>
      }
    />
  );
}

export function WorkList({
  works,
  unread,
  search,
  addButton,
  onOpen,
  onReload,
  isReloading,
  onClear,
  t,
}: {
  works: readonly ListedWork[];
  unread: number;
  search: string;
  addButton: ReactNode;
  onOpen(opened: Opened, row: HTMLElement): void;
  onReload(): void;
  isReloading: boolean;
  onClear(): void;
  t: Translate;
}) {
  if (works.length === 0 && unread === 0) {
    return (
      <EmptyState
        icon={FileCheck}
        title={t("works.none")}
        sub={t("works.noneHint")}
        action={addButton}
      />
    );
  }
  const shown = works.filter(({ title, methodName, documentTitle }) =>
    contains(`${title} ${documentTitle ?? ""} ${methodName ?? ""}`, search),
  );
  const { current = [], recheck = [] } = Object.groupBy(shown, ({ changes }) =>
    changes.length ? "recheck" : "current",
  );
  const rows = (listed: readonly ListedWork[]) => (
    <RecordGroup variant="list">
      {listed.map((work) => (
        <WorkRow key={work.id} work={work} onOpen={onOpen} t={t} />
      ))}
    </RecordGroup>
  );
  return (
    <>
      {unread > 0 && (
        <Notice
          status="danger"
          action={{
            label: t("common.retry"),
            onClick: onReload,
            isPending: isReloading,
          }}
        >
          {t("works.unread", { count: unread })}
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
