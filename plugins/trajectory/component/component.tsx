import { recordedPage, type RecordedPage } from "./evidence";

import {
  TrajectoryReport,
  KIND_FILTERS,
  recordsOf,
  UNFILTERED,
  type KindFilter,
} from "./report";
import { itemText } from "./recordedText";
import { runId } from "./recordFacts";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  failureText,
  isErrorType,
  mutationSettlementIsUnknown,
  type SessionComponentProps,
  type SessionActionInput,
  useTranslator,
} from "@flame/component-sdk";
import { asSessionId, type MutationPromise } from "@flame/runtime-client";
import { Refresh } from "@flame/icons/react";
import type { Session } from "@flame/runtime-client/wire";
import {
  Button,
  isImeKey,
  Panel,
  PanelHeader,
  PanelFooter,
  Form,
  FormActions,
  FormField,
  Notice,
  RecordExcerpt,
  RecordMeta,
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

type Read = {
  loading?: "first" | "next";
  accepted?: RecordedPage;
  /** `after` is the page whose successor could not be read. */
  error?: { cause: unknown; after?: RecordedPage };
};

export function Trajectory({ context, locale }: SessionComponentProps) {
  const { runtime, track, signal: componentSignal, sessionId } = context;
  if (!sessionId)
    throw new Error("Session trajectory requires a Session context");
  const t = useTranslator(catalogs, locale);
  const [kind, setKind] = useState<KindFilter>(UNFILTERED);
  const [run, setRun] = useState<string>(UNFILTERED);
  const [search, setSearch] = useState("");
  const [read, setRead] = useState<Read>({ loading: "first" });
  const reading = useRef<AbortController>(undefined);
  const arrival = useRef<HTMLElement>(undefined);
  const summary = useRef<HTMLParagraphElement>(null);
  const searchElement = useRef<HTMLInputElement>(null);
  const load = useCallback(
    async (previous?: RecordedPage, origin?: HTMLElement) => {
      reading.current?.abort();
      arrival.current = undefined;
      const controller = new AbortController();
      reading.current = controller;
      const signal = AbortSignal.any([componentSignal, controller.signal]);
      setRead((current) => ({
        ...current,
        loading: previous ? "next" : "first",
        error: undefined,
      }));
      try {
        const accepted = await track(() =>
          recordedPage(runtime, sessionId, signal, previous),
        );
        if (!signal.aborted) {
          arrival.current = origin;
          setRead({ accepted });
        }
      } catch (error) {
        if (!signal.aborted)
          setRead(({ accepted }) => ({
            accepted,
            error: { cause: error, after: previous },
          }));
      }
    },
    [runtime, track, componentSignal, sessionId],
  );
  useEffect(() => {
    void load();
    return () => reading.current?.abort();
  }, [load]);
  const { accepted, error } = read;
  useLayoutEffect(() => {
    const origin = arrival.current;
    arrival.current = undefined;
    const active = origin?.ownerDocument.activeElement;
    if (origin && (active === origin || active === origin.ownerDocument.body))
      summary.current?.focus();
  }, [accepted]);
  const runOptions = useMemo(() => {
    const rows = accepted?.page.items ?? [];
    const ids = new Set(rows.map(runId).filter(Boolean));
    if (run !== UNFILTERED) ids.add(run);

    // A page can contain a Run's events without its own start record.
    const format = new Intl.DateTimeFormat(locale, {
      dateStyle: "short",
      timeStyle: "medium",
    });
    const starts = new Map<string, string>();
    const counts = new Map<string, number>();
    const requests = new Map<string, string>();
    for (const row of rows) {
      if (row.kind === "item" && row.item.kind === "user") {
        if (!requests.has(row.item.runId))
          requests.set(row.item.runId, itemText(row.item.body) ?? "");
        continue;
      }
      if (row.kind !== "run") continue;
      if (row.run.taskLabel) requests.set(row.run.id, row.run.taskLabel);
      const start = format.format(new Date(row.trace.occurredAt));
      starts.set(row.run.id, start);
      counts.set(start, (counts.get(start) ?? 0) + 1);
    }
    return [
      { value: UNFILTERED, label: t("run.all"), description: undefined },
      ...Array.from(ids, (value) => {
        const start = starts.get(value);
        const request = requests.get(value);
        if (start && (request || counts.get(start) === 1))
          return { value, label: start, description: request || value };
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
                <SearchField.ClearButton
                  aria-label={t("common.clearFilters")}
                />
              </SearchField.Group>
            </SearchField>
          }
          actions={
            <Tooltip.Button
              aria-label={t("common.refresh")}
              onClick={() => void load()}
              variant="ghost"
              isIconOnly
              isPending={read.loading === "first"}
            >
              <Icon glyph={Refresh} size="md" />
            </Tooltip.Button>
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
                {KIND_FILTERS.map((value) => (
                  <ListBox.Item
                    key={value}
                    id={value}
                    textValue={t(`kind.${value}`)}
                  >
                    <span style={{ flex: 1 }}>{t(`kind.${value}`)}</span>
                    {accepted && (
                      <RecordMeta>
                        {recordsOf(accepted.page.items, value).length}
                      </RecordMeta>
                    )}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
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
                        description={
                          <RecordExcerpt lines={1}>{description}</RecordExcerpt>
                        }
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
      {read.loading && !accepted && <p role="status">{t("common.loading")}</p>}
      {error && (
        <Notice
          status="danger"
          title={t(
            accepted && !error.after ? "common.outOfDate" : "read.failed",
          )}
          action={{
            label: t("common.retry"),
            onClick: () => void load(error.after),
          }}
        >
          {failureText(error.cause)}
        </Notice>
      )}
      {accepted && (
        <>
          <TrajectoryReport
            ref={summary}
            page={accepted.page}
            pageNumber={accepted.number}
            context={context}
            kind={kind}
            run={run}
            search={search}
            onClearFilters={() => {
              setKind(UNFILTERED);
              setRun(UNFILTERED);
              setSearch("");
              searchElement.current?.focus();
            }}
            t={t}
            locale={locale}
          />
          {(accepted.previous || Boolean(accepted.page.next)) && (
            <PanelFooter>
              <Toolbar label={t("pages.label")}>
                <Button
                  focusableWhenDisabled={Boolean(read.loading)}
                  disabled={Boolean(read.loading) || !accepted.previous}
                  onClick={(event) => {
                    if (!accepted.previous) return;
                    arrival.current = event.currentTarget;
                    setRead({ accepted: accepted.previous });
                  }}
                  variant="ghost"
                >
                  {t("pages.older")}
                </Button>
                <Button
                  focusableWhenDisabled={Boolean(read.loading)}
                  disabled={Boolean(read.loading) || !accepted.page.next}
                  isPending={read.loading === "next"}
                  onClick={(event) => void load(accepted, event.currentTarget)}
                  variant="ghost"
                >
                  {t("pages.newer")}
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
  | { phase: "editing"; refusal?: string }
  | { phase: "saving" }
  | {
      phase: "unknown";
      original: MutationPromise<Session>;
      checking?: boolean;
    };

export function RenameSession({
  context,
  locale,
  input: action,
}: SessionComponentProps<SessionActionInput>) {
  const session = context.sessionTarget;
  if (!session || !action)
    throw new Error("A captured Session action is required");
  const t = useTranslator(catalogs, locale);
  const { close } = action;
  const input = useRef<HTMLInputElement>(null);
  const [base, setBase] = useState(session);
  const [title, setTitle] = useState(session.title);
  const [rename, setRename] = useState<Rename>({ phase: "editing" });
  const next = title.trim();
  const canSave =
    !context.signal.aborted &&
    rename.phase === "editing" &&
    next !== "" &&
    next !== base.title;

  useLayoutEffect(() => {
    input.current?.select();
  }, []);

  async function settle(command: MutationPromise<Session>) {
    try {
      await command;
    } catch (error) {
      if (context.signal.aborted) return;
      if (mutationSettlementIsUnknown(error)) {
        setRename({ phase: "unknown", original: command });
        return;
      }
      if (isErrorType(error, "version_conflict")) {
        try {
          const latest = await context.track((signal) =>
            context.runtime.sessions.get(asSessionId(base.id), signal),
          );
          if (context.signal.aborted) return;
          const { id, historyId, version, title } = latest.card.session;
          if (title === next) {
            close();
            return;
          }
          setBase({ id, historyId, version, title });
          setRename({ phase: "editing" });
          return;
        } catch {
          if (context.signal.aborted) return;
        }
      }
      setRename({ phase: "editing", refusal: failureText(error) });
      return;
    }
    if (!context.signal.aborted) close();
  }

  const save = () => {
    if (!canSave) return;
    setRename({ phase: "saving" });
    void settle(
      context.track(() =>
        context.runtime.sessions.update({
          sessionId: base.id,
          version: base.version,
          title: next,
        }),
      ),
    );
  };

  // Only the original command can resolve an uncertain write.
  const check = (original: MutationPromise<Session>) => {
    setRename({ phase: "unknown", original, checking: true });
    void settle(context.track(() => original.retry()));
  };

  return (
    <Form
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
    >
      <FormField>
        <Input
          ref={input}
          aria-label={t("rename.titleLabel")}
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
      </FormField>
      {rename.phase === "unknown" ? (
        <Notice
          status="warning"
          title={t("common.commandUnknown")}
          action={{
            label: t("common.checkResult"),
            onClick: () => check(rename.original),
            isPending: rename.checking,
          }}
        />
      ) : rename.phase === "editing" && rename.refusal ? (
        <Notice status="danger" title={t("rename.failure")}>
          {rename.refusal}
        </Notice>
      ) : (
        base.version !== session.version && (
          <Notice status="warning">
            {t("rename.changed", { title: base.title })}
          </Notice>
        )
      )}
      <FormActions label={t("rename.actions")}>
        <Button
          type="button"
          variant="tertiary"
          onClick={close}
          disabled={rename.phase === "saving"}
        >
          {rename.phase === "unknown" ? action.closeLabel : action.cancelLabel}
        </Button>
        <Button
          type="submit"
          focusableWhenDisabled
          disabled={!canSave}
          variant="primary"
          isPending={rename.phase === "saving"}
        >
          {t("common.save")}
        </Button>
      </FormActions>
    </Form>
  );
}
