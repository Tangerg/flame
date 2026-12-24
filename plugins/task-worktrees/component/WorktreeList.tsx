import type { ReactNode, Ref } from "react";
import type { Translate } from "@flame/component-sdk";
import { GitBranch, Plus } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  formatRelative,
  Hang,
  Icon,
  ListBox,
  Notice,
  Panel,
  PanelHeader,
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
  worktreeTitle,
} from "./worktrees";

export interface ScopeOption {
  value: string;
  label: string;
}

export function WorktreeList({
  t,
  locale,
  worktrees,
  reading,
  emptyReason,
  scope,
  scopes,
  onScope,
  feedback,
  createButton,
  onCreate,
  onOpen,
}: {
  t: Translate;
  locale: string;
  worktrees: readonly Worktree[] | undefined;
  reading: { error?: string; loading: boolean; reload(): void };
  /** Why the chosen repositories have no worktree. */
  emptyReason: string | undefined;
  scope: string;
  /** Empty when every worktree belongs to the current repository. */
  scopes: readonly ScopeOption[];
  onScope(scope: string): void;
  feedback: ReactNode;
  createButton: Ref<HTMLButtonElement>;
  onCreate(): void;
  onOpen(id: string): void;
}) {
  const create = (
    <Button ref={createButton} variant="primary" onClick={onCreate}>
      <Icon glyph={Plus} size="sm" /> {t("create")}
    </Button>
  );
  const none = worktrees?.length === 0 && scopes.length === 0;
  const severalRepositories =
    new Set(worktrees?.map(({ source }) => source.id)).size > 1;
  return (
    <Panel
      label={t("title")}
      header={<PanelHeader title={t("title")} />}
      controls={
        !none && (
          <Toolbar label={t("title")}>
            {scopes.length > 0 && (
              <Hang>
                <Select
                  value={scope}
                  onValueChange={(value) => value !== null && onScope(value)}
                  items={scopes}
                >
                  <Select.Trigger aria-label={t("repository")}>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {(option) => (
                        <ListBox.Item
                          id={option.value}
                          textValue={option.label}
                        >
                          {option.label}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      )}
                    </ListBox>
                  </Select.Popover>
                </Select>
              </Hang>
            )}
            {create}
          </Toolbar>
        )
      }
    >
      {feedback}
      {reading.error && (
        <Notice
          status="danger"
          title={t(worktrees ? "common.outOfDate" : "read.failed")}
          action={{
            label: t("common.retry"),
            onClick: reading.reload,
            isPending: reading.loading,
          }}
        >
          {reading.error}
        </Notice>
      )}
      {!worktrees && !reading.error && (
        <p role="status">{t("common.loading")}</p>
      )}
      {none ? (
        <EmptyState
          icon={GitBranch}
          title={t("emptyTitle")}
          sub={emptyReason ?? t("emptyHint")}
          action={create}
        />
      ) : (
        worktrees?.length === 0 && (
          <EmptyState
            icon={GitBranch}
            size="compact"
            title={emptyReason ?? t("emptySource")}
          />
        )
      )}
      {!!worktrees?.length && (
        <RecordGroup variant="list" aria-label={t("title")}>
          {worktrees.map((worktree) => (
            <WorktreeRow
              key={worktree.task.id}
              t={t}
              locale={locale}
              worktree={worktree}
              namesRepository={severalRepositories}
              onOpen={onOpen}
            />
          ))}
        </RecordGroup>
      )}
    </Panel>
  );
}

function WorktreeRow({
  t,
  locale,
  worktree,
  namesRepository,
  onOpen,
}: {
  t: Translate;
  locale: string;
  worktree: Worktree;
  namesRepository: boolean;
  onOpen(id: string): void;
}) {
  const { id } = worktree.task;
  const condition = conditionOf(worktree.task);
  const time = usedAt(worktree);
  return (
    <RecordButton data-worktree={id} onClick={() => onOpen(id)}>
      <RecordSummary
        title={worktreeTitle(worktree, t)}
        status={
          condition !== "ready" && (
            <RecordMeta tone={CONDITION_TONE[condition]}>
              {t(`state.${condition}`)}
            </RecordMeta>
          )
        }
        description={
          <RecordMeta>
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
