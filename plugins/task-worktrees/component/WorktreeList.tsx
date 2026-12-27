import type { ReactNode, Ref } from "react";
import type { Translate } from "@flame/component-sdk";
import { GitBranch } from "@flame/icons/react";
import {
  EmptyState,
  formatRelative,
  Hang,
  RecordButton,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  Select,
  Toolbar,
} from "@flame/ui";
import {
  conditionOf,
  CONDITION_TONE,
  repositoryName,
  shortCommit,
  usedAt,
  type Worktree,
  worktreeName,
} from "./worktrees";

export interface ScopeOption {
  value: string;
  label: string;
}

export function WorktreeControls({
  t,
  scope,
  scopes,
  onScope,
  create,
}: {
  t: Translate;
  scope: string;
  scopes: readonly ScopeOption[];
  onScope(scope: string): void;
  create: ReactNode;
}) {
  return (
    <Toolbar label={t("title")}>
      {scopes.length > 0 && (
        <Hang>
          <Select
            aria-label={t("repository")}
            value={scope}
            onValueChange={onScope}
            options={scopes}
          />
        </Hang>
      )}
      {create}
    </Toolbar>
  );
}

type OpenWorktree = (worktree: Worktree) => void;

export function WorktreeList({
  t,
  locale,
  worktrees,
  emptyReason,
  create,
  selected,
  selectedRow,
  onOpen,
}: {
  t: Translate;
  locale: string;
  worktrees: readonly Worktree[];
  emptyReason?: string;
  create?: ReactNode;
  selected?: string;
  selectedRow: Ref<HTMLButtonElement>;
  onOpen: OpenWorktree;
}) {
  if (!worktrees.length)
    return create ? (
      <EmptyState
        icon={GitBranch}
        title={t("emptyTitle")}
        sub={emptyReason ?? t("emptyHint")}
        action={create}
      />
    ) : (
      <EmptyState
        icon={GitBranch}
        size="compact"
        title={emptyReason ?? t("emptySource")}
      />
    );

  const severalRepositories =
    new Set(worktrees.map(({ source }) => source.id)).size > 1;
  return (
    <RecordGroup variant="list" aria-label={t("title")}>
      {worktrees.map((worktree) => (
        <WorktreeRow
          key={worktree.task.id}
          ref={selected === worktree.task.id ? selectedRow : undefined}
          t={t}
          locale={locale}
          worktree={worktree}
          namesRepository={severalRepositories}
          onOpen={onOpen}
        />
      ))}
    </RecordGroup>
  );
}

function WorktreeRow({
  ref,
  t,
  locale,
  worktree,
  namesRepository,
  onOpen,
}: {
  ref?: Ref<HTMLButtonElement>;
  t: Translate;
  locale: string;
  worktree: Worktree;
  namesRepository: boolean;
  onOpen: OpenWorktree;
}) {
  const condition = conditionOf(worktree.task);
  const time = usedAt(worktree);
  return (
    <RecordButton ref={ref} onClick={() => onOpen(worktree)}>
      <RecordSummary
        title={worktreeName(worktree, t)}
        status={
          worktree.sessionIssue ? (
            <RecordMeta tone="warning">{t("sessionUnread")}</RecordMeta>
          ) : (
            condition !== "ready" && (
              <RecordMeta tone={CONDITION_TONE[condition]}>
                {t(`state.${condition}`)}
              </RecordMeta>
            )
          )
        }
        description={
          <RecordMeta>
            {worktree.repeated && (
              <span>{t("unnamed", { id: worktree.code })}</span>
            )}
            {namesRepository && <span>{repositoryName(worktree)}</span>}
            <span>{t("basedOn", { commit: shortCommit(worktree) })}</span>
          </RecordMeta>
        }
        time={
          time && <time dateTime={time}>{formatRelative(locale, time)}</time>
        }
      />
    </RecordButton>
  );
}
