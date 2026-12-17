import * as token from "@flame/ui/tokens.stylex";
import {
  type ReactNode,
  type RefObject,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  ArrowLeft,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  FileDiff as FileDiffIcon,
  List,
  Refresh,
} from "@flame/icons/react";
import type { DiffMode, WorkspaceFileChange } from "@flame/runtime-client/wire";
import {
  Button,
  CodeWrapButton,
  DiffBody,
  DiffFileHeader,
  DiffFileList,
  DiffFilePath,
  DiffStat,
  Disclosure,
  EmptyState,
  Facts,
  FilterBar,
  Icon,
  Metadata,
  PanelSection,
  Hang,
  Popover,
  Select,
  Toolbar,
  ToggleButton,
  useContentVisible,
  type DiffFileSummary,
  type DiffLineRange,
  ListBox,
  Tooltip,
} from "@flame/ui";
import { type DiffFile, type Read, type reviewProgress } from "./diffRead";

const COMPARISONS: DiffMode[] = ["worktree", "base"];

const fileSummary = (
  t: Translate,
  file: WorkspaceFileChange,
): DiffFileSummary => ({
  path: file.path,
  status:
    file.status === "modified" &&
    !file.binary &&
    file.added !== undefined &&
    file.removed !== undefined
      ? undefined
      : t(`file.status.${file.status}`),
  added: file.added,
  removed: file.removed,
  binary: file.binary,
  previous: file.previousPath
    ? { path: file.previousPath, label: t("file.renamed") }
    : undefined,
});

export function DiffReaderNavigation({
  t,
  files,
  index,
  filtered,
  changes,
  onOpen,
}: {
  t: Translate;
  files: readonly DiffFile[];
  index: number;
  filtered: boolean;
  changes: string | undefined;
  onOpen: (path: string, navigation: HTMLButtonElement) => void;
}) {
  // A lone file has nowhere to step; its heading already carries its line changes.
  if (files.length < 2) return null;
  return (
    <>
      <Metadata role="status">
        <span aria-hidden="true">
          {index + 1} / {files.length}
        </span>
        <span className="sr-only">
          {changes}
          {" · "}
          {t(filtered ? "navigation.positionMatching" : "navigation.position", {
            position: index + 1,
            total: files.length,
          })}
        </span>
      </Metadata>
      <Tooltip>
        <Button
          aria-label={t("nav.previous")}
          disabled={index <= 0}
          onClick={(event) =>
            onOpen(files[index - 1]!.path, event.currentTarget)
          }
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={ChevronLeft} size="sm" />
        </Button>
        <Tooltip.Content>{t("nav.previous")}</Tooltip.Content>
      </Tooltip>
      <Tooltip>
        <Button
          aria-label={t("nav.next")}
          disabled={index < 0 || index >= files.length - 1}
          onClick={(event) =>
            onOpen(files[index + 1]!.path, event.currentTarget)
          }
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={ChevronRight} size="sm" />
        </Button>
        <Tooltip.Content>{t("nav.next")}</Tooltip.Content>
      </Tooltip>
    </>
  );
}

export function DiffOverview({
  t,
  files,
  matching,
  filtered,
  truncated,
  currentPath,
  listRef,
  progress,
  onlyPending,
  onOnlyPendingChange,
  copyAction,
  onSelect,
}: {
  t: Translate;
  files: readonly DiffFile[];
  matching: readonly DiffFile[];
  filtered: boolean;
  truncated: boolean;
  currentPath: string | null;
  listRef: RefObject<HTMLElement | null>;
  progress: ReturnType<typeof reviewProgress> | undefined;
  onlyPending: boolean;
  onOnlyPendingChange: (pressed: boolean) => void;
  copyAction: ReactNode;
  onSelect: (path: string) => void;
}) {
  const hasMatches = matching.length > 0;
  const comparisonTotal = t(truncated ? "files.included" : "files.changed", {
    count: files.length,
  });
  const matchSummary =
    filtered && hasMatches
      ? t("files.match", { count: matching.length, total: files.length })
      : undefined;
  const textFiles = files.filter((item) => !item.binary);
  const reviewTotal = progress?.states.size ?? 0;
  const reviewSummary =
    progress && reviewTotal > 0
      ? t("review.remaining", { remaining: progress.remaining, total: reviewTotal })
      : undefined;
  const summary = [matchSummary, reviewSummary].filter(Boolean).join(" · ");
  // A total is stated only when every text file reports that count.
  const total = (key: "added" | "removed") =>
    textFiles.every((item) => item[key] !== undefined)
      ? textFiles.reduce((sum, item) => sum + item[key]!, 0)
      : undefined;
  return (
    <PanelSection
      title={comparisonTotal}
      description={summary || undefined}
      actions={
        textFiles.length > 0 ? (
          <>
            {reviewSummary && (
              <ToggleButton
                size="sm"
                variant="ghost"
                pressed={onlyPending}
                onPressedChange={onOnlyPendingChange}
              >
                {t("review.onlyPending")}
              </ToggleButton>
            )}
            <DiffStat
              title={t("stat.title")}
              added={total("added")}
              removed={total("removed")}
            />
            {copyAction}
          </>
        ) : undefined
      }
    >
      <div
        role="status"
        aria-atomic="true"
        className={hasMatches ? "sr-only" : undefined}
      >
        {hasMatches ? (
          (summary || comparisonTotal)
        ) : (
          <EmptyState
            size="compact"
            title={t(
              onlyPending && progress?.remaining === 0
                ? "review.nonePending"
                : "nomatch.title",
            )}
          />
        )}
      </div>
      <DiffFileList
        ref={listRef}
        files={matching.map((item) => {
          const summary = fileSummary(t, item);
          const viewed = progress?.states.get(item.path);
          if (viewed !== "viewed" && viewed !== "changed") return summary;
          const label = t(
            viewed === "viewed" ? "review.viewed" : "review.again",
          );
          return {
            ...summary,
            status: summary.status ? `${summary.status} · ${label}` : label,
          };
        })}
        allPaths={files.map((item) => item.path)}
        rootLabel={t("file.root")}
        label={t("files.region")}
        currentPath={currentPath}
        onSelect={onSelect}
      />
    </PanelSection>
  );
}

type DiffFailure = { title: string; detail: string };

export function DiffReadFeedback({
  t,
  mode,
  loading,
  failure,
  partial,
}: {
  t: Translate;
  mode: DiffMode;
  loading: boolean;
  failure: DiffFailure | undefined;
  partial: boolean;
}) {
  const hasVisibleFeedback = loading || failure !== undefined || partial;
  return (
    <div
      style={
        hasVisibleFeedback
          ? { display: "grid", gap: token.layout.controlGap, minWidth: 0 }
          : { display: "contents" }
      }
    >
      {loading && (
        <Metadata role="status">{t(`status.reading.${mode}`)}</Metadata>
      )}
      {failure && (
        <div role="alert">
          <EmptyState
            icon={FileDiffIcon}
            align="start"
            title={failure.title}
            sub={<span data-copyable="">{failure.detail}</span>}
          />
        </div>
      )}
      {partial && <Metadata role="note">{t("partial")}</Metadata>}
    </div>
  );
}

function DiffFailureDetails({
  t,
  failure,
}: {
  t: Translate;
  failure: DiffFailure | undefined;
}) {
  const detailId = useId();
  if (failure === undefined) return null;
  const label = t("read.failedShort");
  return (
    <Popover>
      <Button variant="ghost" size="sm">
        {label}
        <Icon glyph={ChevronDown} size="xs" />
      </Button>
      <Popover.Content
        placement="bottom start"
        aria-label={label}
        aria-describedby={detailId}
        style={{
          boxSizing: "border-box",
          width: "min(20rem, var(--available-width))",
          maxHeight: "min(20rem, var(--available-height))",
          overflowY: "auto",
          overscrollBehavior: "contain",
          padding: token.space.s3,
        }}
      >
        <Popover.Dialog>
          <div id={detailId}>
            <EmptyState
              align="start"
              size="compact"
              title={failure.title}
              sub={<span data-copyable="">{failure.detail}</span>}
            />
          </div>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}

export function DiffScopeToolbar({
  t,
  scoped,
  mode,
  readingOverview,
  loading,
  failure,
  refreshRef,
  filter,
  reviewAction,
  onShowFiles,
  onMode,
  onRefresh,
}: {
  t: Translate;
  scoped: boolean;
  mode: DiffMode;
  readingOverview: boolean;
  loading: boolean;
  failure: DiffFailure | undefined;
  refreshRef: RefObject<HTMLButtonElement | null>;
  filter: ReactNode;
  reviewAction: ReactNode;
  onShowFiles(): void;
  onMode(mode: DiffMode): void;
  onRefresh(): void;
}) {
  return (
    <div
      style={{
        display: "flex",
        flexWrap: "wrap",
        alignItems: "center",
        columnGap: `calc(${token.space.s3} + ${token.layout.controlGap})`,
        rowGap: token.layout.controlGap,
      }}
    >
      <Toolbar
        label={t("scope.label")}
        actions={
          <>
            {scoped && (
              <Button
                variant="ghost"
                size="sm"
                onClick={onShowFiles}
                aria-label={t("files.show")}
                disabled={readingOverview}
              >
                <Icon glyph={List} size="sm" />
                {t("files.button")}
              </Button>
            )}
            <DiffFailureDetails t={t} failure={failure} />
            <Tooltip>
              <Button
                ref={refreshRef}
                aria-label={t("refresh")}
                onClick={onRefresh}
                variant="ghost"
                isIconOnly
                isPending={loading}
                size="md"
              >
                <Icon glyph={Refresh} size="md" />
              </Button>
              <Tooltip.Content>{t("refresh")}</Tooltip.Content>
            </Tooltip>
            {reviewAction}
          </>
        }
      >
        <Hang>
          <Select
            value={mode}
            onValueChange={(value) => onMode(value as DiffMode)}
            items={COMPARISONS.map((value) => ({
              value,
              label: t(`comparison.${value}`),
            }))}
          >
            <Select.Trigger aria-label={t("comparison.label")}>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {(option) => (
                  <ListBox.Item
                    id={option.value}
                    textValue={option.label}
                    disabled={option.disabled}
                  >
                    {option.label}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                )}
              </ListBox>
            </Select.Popover>
          </Select>
        </Hang>
      </Toolbar>
      {filter && (
        <div style={{ flex: "1 1 12rem", minInlineSize: 0 }}>
          <FilterBar label={t("controls.label")} search={filter} />
        </div>
      )}
    </div>
  );
}

export function DiffReaderToolbar({
  t,
  file,
  heading,
  navigation,
  failure,
  loading,
  readable,
  layout,
  onLayout,
  viewedAction,
  copyAction,
  reviewAction,
  returnsToFiles,
  onShowFiles,
  onRefresh,
}: {
  t: Translate;
  file: DiffFile | undefined;
  heading: RefObject<HTMLHeadingElement | null>;
  navigation: ReactNode;
  failure: DiffFailure | undefined;
  loading: boolean;
  readable: boolean;
  layout: DiffLayout;
  onLayout(layout: DiffLayout): void;
  viewedAction: ReactNode;
  copyAction: ReactNode;
  reviewAction: ReactNode;
  returnsToFiles: boolean;
  onShowFiles(): void;
  onRefresh(): void;
}) {
  const actions = (
    <>
      {navigation}
      <DiffFailureDetails t={t} failure={failure} />
      <Tooltip>
        <Button
          aria-label={t("refresh")}
          onClick={onRefresh}
          variant="ghost"
          isIconOnly
          isPending={loading}
          size="sm"
        >
          <Icon glyph={Refresh} size="sm" />
        </Button>
        <Tooltip.Content>{t("refresh")}</Tooltip.Content>
      </Tooltip>
      {file && !file.binary && readable && (
        <>
          <Select
            value={layout}
            onValueChange={(value) => onLayout(value as DiffLayout)}
            items={[
              { value: "unified", label: t("layout.unified") },
              { value: "split", label: t("layout.split") },
            ]}
          >
            <Select.Trigger aria-label={t("layout.label")}>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {(option) => (
                  <ListBox.Item
                    id={option.value}
                    textValue={option.label}
                    disabled={option.disabled}
                  >
                    {option.label}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                )}
              </ListBox>
            </Select.Popover>
          </Select>
          <CodeWrapButton
            labels={{ wrap: t("patch.wrap"), unwrap: t("patch.unwrap") }}
          />
        </>
      )}
      {viewedAction}
      {copyAction}
      {reviewAction}
    </>
  );
  return (
    <>
      {file && (
        <DiffFileHeader ref={heading} compact file={fileSummary(t, file)} />
      )}
      <Toolbar label={t("navigation.label")} actions={actions}>
        <Button
          variant="ghost"
          size="sm"
          aria-label={returnsToFiles ? t("files.back") : t("files.show")}
          onClick={onShowFiles}
        >
          <Icon glyph={returnsToFiles ? ArrowLeft : List} size="sm" />
          {t("files.button")}
        </Button>
      </Toolbar>
    </>
  );
}

export type DiffLayout = "unified" | "split";

export function DiffManifestNotices({
  t,
  truncated,
  hasFiles,
  missingFile,
}: {
  t: Translate;
  truncated: boolean;
  hasFiles: boolean;
  missingFile: { path: string; outcome: string } | undefined;
}) {
  if (hasFiles)
    return missingFile ? (
      <Metadata>
        <DiffFilePath path={missingFile.path} />
      </Metadata>
    ) : null;

  // A read for one file that returns nothing speaks for that file.
  return (
    <EmptyState
      icon={FileDiffIcon}
      size="compact"
      align="start"
      title={
        missingFile?.outcome ?? t(truncated ? "budget.empty" : "empty.title")
      }
      sub={missingFile ? <DiffFilePath path={missingFile.path} /> : undefined}
    />
  );
}

export function DiffFileReader({
  t,
  file,
  rendered,
  layout,
  label,
  onReviewLines,
}: {
  t: Translate;
  file: DiffFile;
  rendered: { source: string } | undefined;
  layout: "unified" | "split";
  label: string | undefined;
  onReviewLines?: (range: DiffLineRange) => void;
}) {
  return (
    <section aria-label={label}>
      {file.nonUtf8Patch ? (
        <Metadata>{t("file.nonUtf8Patch")}</Metadata>
      ) : file.binary ? (
        <Metadata>{t("file.binary")}</Metadata>
      ) : rendered ? (
        <DiffBody
          key={file.path}
          patch={rendered.source}
          layout={layout}
          label={t("reader.region", { path: file.path })}
          reviewLine={
            onReviewLines
              ? { label: t("review.add"), select: onReviewLines }
              : undefined
          }
        />
      ) : (
        <Metadata>{t("file.noLineChanges")}</Metadata>
      )}
    </section>
  );
}

export function DiffDetails({
  t,
  accepted,
  acceptedStatus,
  file,
  root,
  timeFormat,
  terminal,
}: {
  t: Translate;
  accepted: NonNullable<Read["accepted"]>;
  acceptedStatus?: string;
  file?: DiffFile;
  root: string;
  timeFormat: Intl.DateTimeFormat;
  terminal?: { open(): Promise<void>; refresh(): Promise<void> };
}) {
  const baseline = accepted.diff.baseline;
  const baselineArgs =
    baseline.type === "emptyTree"
      ? undefined
      : {
          ref: t(
            baseline.type === "head" ? "baseline.head" : "baseline.mergeBase",
          ),
          commit: baseline.commit,
        };
  const shortBaseline = baselineArgs
    ? t("baseline.label", { ...baselineArgs, commit: baselineArgs.commit.slice(0, 8) })
    : t("baseline.emptyTree");
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger style={{ flex: "0 1 auto" }}>
          {acceptedStatus ? (
            <span
              style={{
                display: "flex",
                flexWrap: "wrap",
                alignItems: "baseline",
                minInlineSize: 0,
                columnGap: token.space.s2,
              }}
            >
              <span>{acceptedStatus}</span>
              <span style={{ color: token.color.muted }}>{shortBaseline}</span>
            </span>
          ) : shortBaseline}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          {file && (
            <Facts
              values={[
                [t("details.file"), <DiffFilePath path={file.path} />],
                [
                  t("file.renamed"),
                  file.previousPath && (
                    <DiffFilePath path={file.previousPath} />
                  ),
                ],
              ]}
            />
          )}
          <Metadata>
            {baseline.type === "emptyTree"
              ? t("details.emptyTree")
              : accepted.query.mode === "worktree"
                ? t("details.worktree")
                : t("details.base")}
          </Metadata>
          {baselineArgs && (
            <Metadata>{t("baseline.label", baselineArgs)}</Metadata>
          )}
          <Metadata>
            <DiffFilePath path={root} />
          </Metadata>
          <Metadata>
            <time dateTime={accepted.at}>
              {t("read.at", { time: timeFormat.format(new Date(accepted.at)) })}
            </time>
          </Metadata>
          {terminal && (
            <DiffTerminalHandoff
              t={t}
              open={terminal.open}
              refresh={terminal.refresh}
            />
          )}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

function DiffTerminalHandoff({
  t,
  open,
  refresh,
}: {
  t: Translate;
  open(): Promise<void>;
  refresh(): Promise<void>;
}) {
  const visible = useContentVisible();
  const trigger = useRef<HTMLButtonElement>(null);
  const waitingForReturn = useRef(false);
  const [outcome, setOutcome] = useState<
    { kind: "opening" | "opened" } | { kind: "failed"; reason: unknown }
  >();
  useEffect(() => {
    const host = trigger.current?.ownerDocument.defaultView;
    if (!visible || !host) return;
    const onReturn = () => {
      if (!waitingForReturn.current) return;
      waitingForReturn.current = false;
      void refresh();
    };
    host.addEventListener("focus", onReturn);
    return () => host.removeEventListener("focus", onReturn);
  }, [visible, refresh]);

  const launchTerminal = async () => {
    setOutcome({ kind: "opening" });
    waitingForReturn.current = true;
    try {
      await open();
      setOutcome({ kind: "opened" });
    } catch (reason) {
      waitingForReturn.current = false;
      setOutcome({ kind: "failed", reason });
    }
  };

  const opening = outcome?.kind === "opening";
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button
        ref={trigger}
        variant="ghost"
        size="sm"
        focusableWhenDisabled
        disabled={opening}
        aria-busy={opening}
        onClick={() => void launchTerminal()}
      >
        {t("terminal.open")}
      </Button>
      {outcome?.kind === "opened" && (
        <Metadata role="status">{t("terminal.opened")}</Metadata>
      )}
      {outcome?.kind === "failed" && (
        <Metadata role="alert" title={failureText(outcome.reason, "")}>
          {t("terminal.failed")}
        </Metadata>
      )}
    </div>
  );
}
