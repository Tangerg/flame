import {
  TrajectoryReport,
  KIND_FILTERS,
  UNFILTERED,
  type KindFilter,
} from "./report";
import { runId } from "./recordFacts";
import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  failureText,
  isErrorType,
  mutationSettlementIsUnknown,
  type PluginComponentProps,
  type SessionActionInput,
  useTranslator,
} from "@flame/component-sdk";
import { asSessionId, type MutationPromise } from "@flame/runtime-client";
import { Refresh } from "@flame/icons/react";
import type {
  Page,
  Session,
  TrajectoryEntry,
} from "@flame/runtime-client/wire";
import {
  Button,
  isImeKey,
  Panel,
  PanelHeader,
  PanelFooter,
  Form,
  FormActions,
  RecordBody,
  RecordSummary,
  SearchField,
  FilterBar,
  Select,
  Toolbar,
  Input,
  ListBox,
  Tooltip,
  Icon,
} from "@flame/ui";
import { catalogs } from "./catalogs";
export { SessionTransfers } from "./transfers";

type AcceptedPage = {
  page: Page<TrajectoryEntry>;
  cursors: (string | undefined)[];
  includeDescendants: boolean;
};

type Read = {
  loading: boolean;
  accepted?: AcceptedPage;
  error?: { cause: unknown };
};

export function Trajectory({ context, locale }: PluginComponentProps) {
  const { runtime, track, signal: componentSignal, sessionId } = context;
  if (!sessionId)
    throw new Error("Session trajectory requires a Session context");
  const t = useTranslator(catalogs, locale);
  const [kind, setKind] = useState<KindFilter>(UNFILTERED);
  const [run, setRun] = useState<string>(UNFILTERED);
  const [search, setSearch] = useState("");
  const [read, setRead] = useState<Read>({ loading: true });
  const reading = useRef<AbortController>(undefined);
  const arrival = useRef<HTMLElement>(undefined);
  const summary = useRef<HTMLParagraphElement>(null);
  const searchElement = useRef<HTMLInputElement>(null);
  const load = useCallback(
    async (
      cursors: (string | undefined)[] = [undefined],
      capturedDescendants?: boolean,
      origin?: HTMLElement,
    ) => {
      reading.current?.abort();
      arrival.current = undefined;
      const controller = new AbortController();
      reading.current = controller;
      const signal = AbortSignal.any([componentSignal, controller.signal]);
      setRead((previous) => ({ ...previous, loading: true, error: undefined }));
      try {
        const includeDescendants =
          capturedDescendants ??
          Boolean(
            (await track(() => runtime.runtime.discover(signal))).capabilities
              .features?.childRuns?.enabled,
          );
        signal.throwIfAborted();
        const page = await track(() =>
          runtime.sessions.trajectory(
            {
              sessionId,
              ...(includeDescendants ? { includeDescendants: true } : {}),
              cursor: cursors.at(-1),
              limit: 100,
            },
            signal,
          ),
        );
        if (!signal.aborted) {
          arrival.current = origin;
          setRead({
            loading: false,
            accepted: { page, cursors, includeDescendants },
          });
        }
      } catch (error) {
        if (!signal.aborted)
          setRead((previous) => ({
            ...previous,
            loading: false,
            error: { cause: error },
          }));
      }
    },
    [runtime, track, componentSignal, sessionId],
  );
  useEffect(() => {
    void load();
    return () => reading.current?.abort();
  }, [load]);
  const accepted = read.accepted;
  useLayoutEffect(() => {
    const origin = arrival.current;
    arrival.current = undefined;
    const active = origin?.ownerDocument.activeElement;
    if (origin && (active === origin || active === origin.ownerDocument.body))
      summary.current?.focus();
  }, [accepted]);
  const runOptions = useMemo(() => {
    const rows = accepted?.page.data ?? [];
    const ids = new Set(rows.map(runId));
    if (run !== UNFILTERED) ids.add(run);

    // A page can contain a Run's events without its own start record.
    const format = new Intl.DateTimeFormat(locale, {
      dateStyle: "short",
      timeStyle: "medium",
    });
    const starts = new Map<string, string>();
    const counts = new Map<string, number>();
    for (const row of rows) {
      if (row.type !== "run") continue;
      const start = format.format(new Date(row.occurredAt));
      starts.set(row.run.id, start);
      counts.set(start, (counts.get(start) ?? 0) + 1);
    }
    return [
      { value: UNFILTERED, label: t("run.all"), description: undefined },
      ...Array.from(ids, (value) => {
        const start = starts.get(value);
        if (start && counts.get(start) === 1)
          return { value, label: start, description: value };
        return {
          value,
          label: value || t("value.sessionOnly"),
          description: undefined,
        };
      }),
    ];
  }, [accepted, locale, run, t]);

  return (
    <Panel
      label={t("panel.title")}
      header={<PanelHeader size="md" title={t("panel.title")} />}
      controls={
        <FilterBar
          label={t("controls.label")}
          search={
            <SearchField value={search} onClear={() => setSearch("")}>
              <SearchField.Group>
                <SearchField.SearchIcon />
                <SearchField.Input
                  ref={searchElement}
                  id="search"
                  aria-label={t("search.label")}
                  placeholder={t("search.placeholder")}
                  onChange={(event) => setSearch(event.target.value)}
                />
                <SearchField.ClearButton aria-label={t("search.clear")} />
              </SearchField.Group>
            </SearchField>
          }
          actions={
            <Tooltip>
              <Button
                aria-label={t("refresh")}
                onClick={() =>
                  void (accepted
                    ? load(accepted.cursors, accepted.includeDescendants)
                    : load())
                }
                variant="ghost"
                isIconOnly
                isPending={read.loading}
                size="md"
              >
                <Icon glyph={Refresh} size="md" />
              </Button>
              <Tooltip.Content>{t("refresh")}</Tooltip.Content>
            </Tooltip>
          }
        >
          <Select
            value={kind}
            onValueChange={(value) => value !== null && setKind(value)}
            items={KIND_FILTERS.map((value) => ({
              value,
              label: t(`kind.${value}`),
            }))}
          >
            <Select.Trigger aria-label={t("kind.label")} id="kind">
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
          <Select
            value={run}
            onValueChange={(value) => value !== null && setRun(value)}
            items={runOptions}
          >
            <Select.Trigger
              aria-label={t("run.label")}
              aria-description={
                runOptions.find((item) => item.value === run)?.description
              }
              id="run"
            >
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {runOptions.map(({ value, label, description }) => (
                  <ListBox.Item
                    key={value}
                    id={value}
                    textValue={description ?? label}
                  >
                    {description ? (
                      <RecordSummary
                        title={label}
                        description={description}
                        size="sm"
                      />
                    ) : (
                      label
                    )}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </Select.Popover>
          </Select>
        </FilterBar>
      }
    >
      {read.loading && <p role="status">{t("status.reading")}</p>}
      {read.error && (
        <div role="alert">
          <RecordBody>
            {t("status.error", {
              error: failureText(read.error.cause, t("read.failed")),
            })}
          </RecordBody>
        </div>
      )}
      {accepted && (
        <>
          <TrajectoryReport
            ref={summary}
            page={accepted.page}
            pageNumber={accepted.cursors.length}
            kind={kind}
            run={run}
            search={search}
            stale={Boolean(read.error)}
            onClearFilters={() => {
              setKind(UNFILTERED);
              setRun(UNFILTERED);
              setSearch("");
              searchElement.current?.focus();
            }}
            t={t}
            locale={locale}
          />
          {(accepted.cursors.length > 1 ||
            Boolean(accepted.page.nextCursor)) && (
            <PanelFooter>
              {" "}
              <Toolbar label={t("pages.label")}>
                <Button
                  focusableWhenDisabled={read.loading}
                  disabled={read.loading || accepted.cursors.length === 1}
                  onClick={(event) =>
                    void load(
                      accepted.cursors.slice(0, -1),
                      accepted.includeDescendants,
                      event.currentTarget,
                    )
                  }
                  variant="ghost"
                >
                  {t("pages.newer")}
                </Button>
                <Button
                  focusableWhenDisabled={read.loading}
                  disabled={read.loading || !accepted.page.nextCursor}
                  onClick={(event) =>
                    void load(
                      [...accepted.cursors, accepted.page.nextCursor!],
                      accepted.includeDescendants,
                      event.currentTarget,
                    )
                  }
                  variant="ghost"
                >
                  {t("pages.older")}
                </Button>
              </Toolbar>
            </PanelFooter>
          )}
        </>
      )}
    </Panel>
  );
}

type Rename =
  | { phase: "editing"; failed?: boolean }
  | { phase: "saving" | "checking" }
  | { phase: "unknown"; original: MutationPromise<Session> };

export function RenameSession({
  context,
  locale,
  input: action,
}: PluginComponentProps<SessionActionInput>) {
  const session = context.sessionTarget;
  if (!session || !action)
    throw new Error("A captured Session action is required");
  const t = useTranslator(catalogs, locale);
  const { close } = action;
  const input = useRef<HTMLInputElement>(null);
  const feedback = useId();
  const [base, setBase] = useState(session);
  const [title, setTitle] = useState(session.title);
  const [rename, setRename] = useState<Rename>({ phase: "editing" });
  const busy = rename.phase === "saving" || rename.phase === "checking";
  const checking = rename.phase === "unknown" || rename.phase === "checking";
  const next = title.trim();
  const canSubmit =
    !context.signal.aborted &&
    !busy &&
    (checking || (next !== "" && next !== base.title));
  const message = checking
    ? t("rename.unconfirmed")
    : rename.phase === "editing" && rename.failed
      ? t("rename.failure")
      : base.revision !== session.revision
        ? t("rename.changed", { title: base.title })
        : undefined;

  useLayoutEffect(() => {
    input.current?.select();
  }, []);

  async function submit() {
    if (!canSubmit) return;
    // Only the original command can resolve an uncertain write.
    const command =
      rename.phase === "unknown"
        ? context.track(() => rename.original.retry())
        : context.track(() =>
            context.runtime.sessions.update({
              sessionId: base.id,
              expectedRevision: base.revision,
              title: next,
            }),
          );
    setRename({ phase: checking ? "checking" : "saving" });
    try {
      await command;
    } catch (error) {
      if (context.signal.aborted) return;
      if (mutationSettlementIsUnknown(error)) {
        setRename({ phase: "unknown", original: command });
        return;
      }
      if (isErrorType(error, "revision_conflict")) {
        try {
          const latest = await context.track((signal) =>
            context.runtime.sessions.get(asSessionId(base.id), signal),
          );
          if (context.signal.aborted) return;
          if (latest.title === next) {
            close();
            return;
          }
          setBase({
            id: latest.id,
            revision: latest.revision,
            title: latest.title,
          });
          setRename({ phase: "editing" });
          return;
        } catch {
          if (context.signal.aborted) return;
        }
      }
      setRename({ phase: "editing", failed: true });
      return;
    }
    if (!context.signal.aborted) close();
  }

  return (
    <Form
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      <Input
        ref={input}
        aria-label={t("rename.titleLabel")}
        aria-describedby={message ? feedback : undefined}
        autoFocus
        autoComplete="off"
        value={title}
        onChange={(event) => setTitle(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Enter" && isImeKey(event.nativeEvent))
            event.preventDefault();
        }}
        readOnly={rename.phase !== "editing"}
      />
      {message && (
        <p id={feedback} role="alert">
          {message}
        </p>
      )}
      <FormActions label={t("rename.actions")}>
        <Button
          type="button"
          variant="tertiary"
          onClick={close}
          disabled={busy}
        >
          {checking ? action.closeLabel : action.cancelLabel}
        </Button>
        <Button
          type="submit"
          focusableWhenDisabled
          disabled={!canSubmit}
          variant="primary"
          isPending={busy}
        >
          {checking ? t("rename.check") : t("rename.save")}
        </Button>
      </FormActions>
    </Form>
  );
}
