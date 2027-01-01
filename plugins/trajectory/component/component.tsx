import { recordedPage, type RecordedPage } from "./evidence";

import {
  TrajectoryReport,
  findRecords,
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
  useRef,
  useState,
} from "react";
import {
  failureText,
  isErrorType,
  mutationSettlementIsUnknown,
  ResultCheck,
  type SessionComponentProps,
  type SessionActionInput,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import { asSessionId, type MutationPromise } from "@flame/runtime-client";
import { Refresh } from "@flame/icons/react";
import type { Session } from "@flame/runtime-client/wire";
import {
  ResultPager,
  Button,
  isImeKey,
  Panel,
  PanelHeader,
  PanelFooter,
  PanelFeedback,
  Form,
  FormActions,
  FormField,
  Notice,
  FilterBar,
  Select,
  Input,
  Tooltip,
  Icon,
  SkeletonList,
} from "@flame/ui";
import { catalogs } from "./catalogs";
export { SessionTransfers } from "./transfers";

type RunNames = ReadonlyMap<string, { at?: string; request?: string }>;

function runNames(accepted: RecordedPage, previous?: RunNames): RunNames {
  const names = new Map(previous);
  for (const row of accepted.page.items) {
    if (row.kind === "run") {
      names.set(row.run.id, {
        at: row.trace.occurredAt,
        request: row.run.taskLabel || names.get(row.run.id)?.request,
      });
    } else if (row.kind === "item" && row.item.kind === "user") {
      const id = row.item.runId;
      const known = names.get(id);
      if (!known?.request) {
        names.set(id, { ...known, request: itemText(row.item.body) });
      }
    }
  }
  return names;
}

type Read = {
  runs: RunNames;
  loading?: "first" | "next";
  accepted?: RecordedPage;
  /** `after` is the page whose successor could not be read. */
  error?: { cause: unknown; after?: RecordedPage };
};

function runOptions(
  { accepted, runs }: Read,
  chosen: string,
  locale: string,
  t: Translate,
) {
  const ids = new Set(accepted?.page.items.map(runId));
  if (chosen !== UNFILTERED) ids.add(chosen);
  const format = new Intl.DateTimeFormat(locale, {
    dateStyle: "short",
    timeStyle: "medium",
  });
  const starts = new Map<string, string>();
  const counts = new Map<string, number>();
  for (const id of ids) {
    const at = runs.get(id)?.at;
    if (!at) continue;
    const start = format.format(new Date(at));
    starts.set(id, start);
    counts.set(start, (counts.get(start) ?? 0) + 1);
  }
  return [
    { value: UNFILTERED, label: t("run.all"), description: undefined },
    ...Array.from(ids, (value) => {
      const start = starts.get(value);
      const request = runs.get(value)?.request;
      if (start && (request || counts.get(start) === 1)) {
        return { value, label: start, description: request || value };
      }
      return {
        value,
        label: value || t("value.sessionOnly"),
        description: request,
      };
    }),
  ];
}

export function Trajectory({ context, locale }: SessionComponentProps) {
  const { runtime, track, signal: componentSignal, sessionId } = context;
  if (!sessionId) {
    throw new Error("Session trajectory requires a Session context");
  }
  const t = useTranslator(catalogs, locale);
  const [kind, setKind] = useState<KindFilter>(UNFILTERED);
  const [run, setRun] = useState<string>(UNFILTERED);
  const [search, setSearch] = useState("");
  const [read, setRead] = useState<Read>(() => ({
    loading: "first",
    runs: new Map(),
  }));
  const reading = useRef<AbortController>(undefined);
  const summary = useRef<HTMLParagraphElement>(null);
  const searchElement = useRef<HTMLInputElement>(null);
  const load = useCallback(
    async (previous?: RecordedPage) => {
      reading.current?.abort();
      const controller = new AbortController();
      reading.current = controller;
      const signal = AbortSignal.any([componentSignal, controller.signal]);
      setRead((current) => ({
        ...current,
        loading: previous ? "next" : "first",
        error: current.error?.after === previous ? current.error : undefined,
      }));
      try {
        const accepted = await track(() =>
          recordedPage(runtime, sessionId, signal, previous),
        );
        if (signal.aborted) return;
        setRead((current) => ({
          accepted,
          runs: runNames(
            accepted,
            current.accepted?.historyId === accepted.historyId
              ? current.runs
              : undefined,
          ),
        }));
      } catch (cause) {
        if (signal.aborted) return;
        const error = { cause, after: previous };
        setRead(({ accepted, runs }) => ({ accepted, runs, error }));
      }
    },
    [runtime, track, componentSignal, sessionId],
  );
  useEffect(() => {
    void load();
    return () => reading.current?.abort();
  }, [load]);
  const { accepted, error, runs } = read;
  const options = runOptions(read, run, locale, t);
  const found = accepted && findRecords(accepted.page.items, run, search, t);
  const filtered = kind !== UNFILTERED || run !== UNFILTERED || search !== "";
  const clearFilters = () => {
    setKind(UNFILTERED);
    setRun(UNFILTERED);
    setSearch("");
    searchElement.current?.focus();
  };

  return (
    <Panel
      label={t("panel.title")}
      view={JSON.stringify([
        accepted?.historyId,
        accepted?.number,
        kind,
        run,
        search,
      ])}
      footer={
        accepted &&
        (accepted.previous || accepted.page.next) && (
          <PanelFooter>
            <ResultPager
              label={t("pages.label")}
              labels={{ previous: t("pages.older"), next: t("pages.newer") }}
              previous={!!accepted.previous}
              next={!!accepted.page.next}
              loading={
                read.loading === "next" && !error ? "next" : !!read.loading
              }
              start={{ page: accepted.number, first: summary }}
              onMove={(direction) => {
                if (direction === "next") {
                  void load(accepted);
                } else if (accepted.previous) {
                  setRead({ accepted: accepted.previous, runs });
                }
              }}
            />
          </PanelFooter>
        )
      }
      header={<PanelHeader size="md" title={t("panel.title")} />}
      controls={
        <FilterBar
          label={t("controls.label")}
          search={{
            id: "search",
            ref: searchElement,
            label: t("search.label"),
            placeholder: t("search.placeholder"),
            clearLabel: t("common.clearSearch"),
            value: search,
            onValueChange: setSearch,
          }}
          actions={
            <Tooltip.Button
              aria-label={t("common.refresh")}
              onClick={() => void load()}
              variant="ghost"
              isIconOnly
              isPending={read.loading === "first" && !error}
              disabled={!!read.loading && !!error}
            >
              <Icon glyph={Refresh} />
            </Tooltip.Button>
          }
        >
          <Select
            id="kind"
            aria-label={t("kind.label")}
            value={kind}
            onValueChange={setKind}
            options={KIND_FILTERS.map((value) => ({
              value,
              label: t(`kind.${value}`),
              detail: found && String(recordsOf(found, value).length),
            }))}
          />
          <Select
            id="run"
            aria-label={t("run.label")}
            aria-description={
              options.find((item) => item.value === run)?.description
            }
            value={run}
            onValueChange={setRun}
            options={options}
          />
        </FilterBar>
      }
    >
      {read.loading && !accepted && !error && (
        <SkeletonList label={t("common.loading")} />
      )}
      {error && (
        <PanelFeedback>
          <Notice
            status="danger"
            title={t(
              error.after
                ? "pages.failed"
                : accepted
                  ? "common.outOfDate"
                  : "read.failed",
            )}
            action={{
              label: t("common.retry"),
              onClick: () => void load(error.after),
              isPending: !!read.loading,
              finalFocus: accepted ? summary : searchElement,
            }}
          >
            {failureText(error.cause, t)}
          </Notice>
        </PanelFeedback>
      )}
      {accepted && found && (
        <TrajectoryReport
          ref={summary}
          page={accepted.page}
          pageNumber={accepted.number}
          context={context}
          entries={recordsOf(found, kind)}
          kind={kind}
          onClearFilters={filtered ? clearFilters : undefined}
          t={t}
          locale={locale}
        />
      )}
    </Panel>
  );
}

type Rename =
  | { phase: "editing"; refusal?: unknown }
  | { phase: "saving" }
  | { phase: "unread"; error: unknown; reading?: boolean }
  | {
      phase: "unknown";
      original: MutationPromise<Session>;
      error: unknown;
      checking?: boolean;
    };

export function RenameSession({
  context,
  locale,
  input: action,
}: SessionComponentProps<SessionActionInput>) {
  const session = context.sessionTarget;
  if (!session || !action) {
    throw new Error("A captured Session action is required");
  }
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

  async function refreshTitle() {
    if (rename.phase === "unread") setRename({ ...rename, reading: true });
    try {
      const { card } = await context.track((signal) =>
        context.runtime.sessions.get(asSessionId(base.id), signal),
      );
      if (context.signal.aborted) return;
      const { id, historyId, version, title } = card.session;
      if (title === next) {
        close();
        return;
      }
      setBase({ id, historyId, version, title });
      setRename({ phase: "editing" });
    } catch (error) {
      if (!context.signal.aborted) setRename({ phase: "unread", error });
    }
  }

  async function settle(command: MutationPromise<Session>) {
    try {
      await command;
    } catch (error) {
      if (context.signal.aborted) return;
      if (mutationSettlementIsUnknown(error)) {
        setRename({ phase: "unknown", original: command, error });
        return;
      }
      if (isErrorType(error, "version_conflict")) return refreshTitle();
      setRename({ phase: "editing", refusal: error });
      return;
    }
    if (!context.signal.aborted) close();
  }

  function save() {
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
  }

  function check() {
    if (rename.phase !== "unknown" || rename.checking) return;
    setRename({ ...rename, checking: true });
    void settle(context.track((signal) => rename.original.retry({ signal })));
  }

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
            if (event.key === "Enter" && isImeKey(event.nativeEvent)) {
              event.preventDefault();
            }
          }}
          readOnly={
            rename.phase === "saving" ||
            rename.phase === "unknown" ||
            (rename.phase === "unread" && rename.reading)
          }
        />
      </FormField>
      {rename.phase === "unknown" ? (
        <ResultCheck
          t={t}
          error={rename.error}
          checking={rename.checking}
          check={check}
          finalFocus={input}
        />
      ) : rename.phase === "unread" ? (
        <Notice
          status="danger"
          title={t("rename.unread")}
          action={{
            label: t("common.retry"),
            onClick: () => void refreshTitle(),
            isPending: rename.reading,
            finalFocus: input,
          }}
        >
          {failureText(rename.error, t)}
        </Notice>
      ) : rename.phase === "editing" && rename.refusal !== undefined ? (
        <Notice status="danger" title={t("rename.failure")}>
          {failureText(rename.refusal, t)}
        </Notice>
      ) : (
        base.version !== session.version && (
          <Notice status="warning">
            {t("rename.changed", {
              title: base.title || t("common.untitledSession"),
            })}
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
