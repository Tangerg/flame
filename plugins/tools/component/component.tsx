import { useRef, useState } from "react";
import {
  failureText,
  isErrorType,
  localizedText,
  mutationSettlementIsUnknown,
  type PluginComponentProps,
  ResultCheck,
  SnapshotStatus,
  type Translate,
  useContextState,
  useRuntimeSnapshot,
  useTranslator,
} from "@flame/component-sdk";
import type { Topic } from "@flame/runtime-client/wire";
import { Wrench } from "@flame/icons/react";
import {
  Button,
  Disclosure,
  EmptyState,
  FilterBar,
  ListRow,
  Notice,
  PanelSection,
  PinnedList,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  SearchField,
  Switch,
  Table,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
import {
  changeTool,
  type OfferedTool,
  readTools,
  SWITCHES,
  type SwitchName,
  type ToolCommand,
} from "./tools";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const TOPICS: Topic[] = [
  { name: "tools" },
  { name: "policy" },
  { name: "plugins" },
];
const KINDS = ["plugin", "server"] as const;
const COLUMNS = ["enabled", "autoApprove"] as const;
const OUTDATED = [
  "source_changed",
  "version_conflict",
  "rule_conflict",
] as const;

const titleOf = ({ title, name }: OfferedTool) => title ?? name;
const words = (text: string) => text.toLowerCase().replace(/[\s_-]+/g, " ");

/** The sources in the words of the reader, with the tools that a search is about. */
function find(tools: readonly OfferedTool[], query: string, locale: string) {
  const matches = (...texts: (string | undefined)[]) =>
    texts.some((text) => text?.toLowerCase().includes(query));
  return Array.from(
    Map.groupBy(tools, ({ source }) => source),
    ([source, offered]) => {
      const title = localizedText(source.title, source.localizedTitles, locale);
      return {
        source,
        title,
        tools: matches(title)
          ? offered
          : offered.filter(({ title, name, description }) =>
              matches(title, name, description),
            ),
      };
    },
  )
    .filter(({ tools }) => tools.length > 0)
    .sort((one, other) => one.title.localeCompare(other.title, locale));
}

interface Change {
  readonly name: SwitchName;
  readonly on: boolean;
  readonly tool: OfferedTool;
  readonly command: ToolCommand;
}

type Unsettled = Change &
  (
    | { phase: "sending" }
    | { phase: "refused" | "unanswered" | "checking"; error: unknown }
  );

interface Switches {
  readonly unsettled: ReadonlyMap<string, Unsettled>;
  control(key: string, element: HTMLElement | null): void;
  turn(name: SwitchName, tool: OfferedTool, on: boolean): Promise<void>;
}

const NOTHING: Switches["unsettled"] = new Map();
const switchKey = (name: SwitchName, tool: OfferedTool) =>
  `${name} ${tool.name}`;

export function Tools({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const catalog = useRuntimeSnapshot<readonly OfferedTool[]>(
    context,
    TOPICS,
    (signal) => readTools(context.runtime, signal),
  );
  const [unsettled = NOTHING, setUnsettled] =
    useContextState<Switches["unsettled"]>(context);
  const [search, setSearch] = useState("");
  const field = useRef<HTMLInputElement>(null);
  const controls = useRef(new Map<string, HTMLElement>());

  const note = (key: string, next?: Unsettled) =>
    setUnsettled((current) => {
      const all = new Map(current);
      if (next) all.set(key, next);
      else all.delete(key);
      return all;
    });
  async function settle(key: string, pending: Unsettled) {
    const { tool, command } = pending;
    note(key, pending);
    try {
      const change = await context.track(() => command.change);
      catalog.adopt((tools) => tools && changeTool(tools, tool, change));
      note(key);
    } catch (error) {
      const isUnanswered = mutationSettlementIsUnknown(error);
      const phase = isUnanswered ? "unanswered" : "refused";
      note(key, { ...pending, phase, error });
      if (!isUnanswered) catalog.reload();
    }
  }
  const switches: Switches = {
    unsettled,
    control(key, element) {
      if (element) controls.current.set(key, element);
      else controls.current.delete(key);
    },
    turn(name, tool, on) {
      return settle(switchKey(name, tool), {
        phase: "sending",
        name,
        tool,
        on,
        command: SWITCHES[name].turn(context.runtime, tool, on),
      });
    },
  };

  function feedback(pending: Unsettled, key: string) {
    if (pending.phase === "sending") return null;
    const { name, tool, on, phase, error } = pending;
    const title = t(on ? `${name}.aria` : `${name}.off`, {
      tool: titleOf(tool),
    });
    const finalFocus = () => controls.current.get(key) ?? field.current;
    if (phase === "refused")
      return (
        <Notice
          key={key}
          status="danger"
          title={title}
          action={{
            label: t("common.close"),
            onClick: () => note(key),
            finalFocus,
          }}
        >
          {OUTDATED.some((code) => isErrorType(error, code))
            ? t("refused.changed")
            : failureText(error, t)}
        </Notice>
      );
    return (
      <ResultCheck
        key={key}
        title={title}
        t={t}
        error={error}
        checking={phase === "checking"}
        finalFocus={finalFocus}
        check={() =>
          void settle(key, {
            ...pending,
            phase: "checking",
            command: pending.command.check(context.signal),
          })
        }
      />
    );
  }

  const tools = catalog.value;
  const query = search.trim().toLowerCase();
  const sources = tools && find(tools, query, locale);
  return (
    <PinnedList
      feedback={Array.from(unsettled, ([key, pending]) =>
        feedback(pending, key),
      )}
      controls={
        <FilterBar
          label={t("title")}
          search={
            <SearchField
              ref={field}
              aria-label={t("search")}
              placeholder={t("search")}
              clearLabel={t("common.clearSearch")}
              value={search}
              onValueChange={setSearch}
            />
          }
        />
      }
    >
      <SnapshotStatus snapshot={catalog} failed={t("read.failed")} t={t} />
      {sources?.length === 0 && (
        <EmptyState
          icon={Wrench}
          size="compact"
          title={t(tools?.length ? "common.noMatches" : "empty")}
          action={
            Boolean(tools?.length) && (
              <Button
                variant="tertiary"
                size="sm"
                onClick={() => {
                  setSearch("");
                  field.current?.focus();
                }}
              >
                {t("common.clearSearch")}
              </Button>
            )
          }
        />
      )}
      {KINDS.map((kind) => {
        const members =
          sources?.filter(({ source }) => source.kind === kind) ?? [];
        return (
          members.length > 0 && (
            <PanelSection key={kind} title={t(`group.${kind}`)}>
              <RecordGroup variant="list">
                {members.map((member) => (
                  <SourceRow
                    key={member.source.id}
                    title={member.title}
                    tools={member.tools}
                    isFound={query !== ""}
                    switches={switches}
                    t={t}
                  />
                ))}
              </RecordGroup>
            </PanelSection>
          )
        );
      })}
    </PinnedList>
  );
}

function SourceRow({
  title,
  tools,
  isFound,
  switches,
  t,
}: {
  title: string;
  tools: readonly OfferedTool[];
  isFound: boolean;
  switches: Switches;
  t: Translate;
}) {
  const off = tools.filter(({ enabled }) => !enabled).length;
  return (
    <ListRow>
      <Disclosure
        key={String(isFound)}
        defaultOpen={isFound}
        summary={
          <RecordSummary
            title={title}
            status={
              <RecordMeta>
                <span>{t("count", { count: tools.length })}</span>
                {off > 0 && <span>{t("off", { count: off })}</span>}
              </RecordMeta>
            }
          />
        }
      >
        <Table label={t("label", { source: title })} layout="controls">
          <Table.Header>
            <Table.Column isRowHeader>{t("tool")}</Table.Column>
            {COLUMNS.map((name) => (
              <Table.Column key={name}>{t(name)}</Table.Column>
            ))}
          </Table.Header>
          <Table.Body>
            {tools.map((tool) => (
              <ToolRow key={tool.name} tool={tool} switches={switches} t={t} />
            ))}
          </Table.Body>
        </Table>
      </Disclosure>
    </ListRow>
  );
}

function ToolRow({
  tool,
  switches: { unsettled, turn, control },
  t,
}: {
  tool: OfferedTool;
  switches: Switches;
  t: Translate;
}) {
  const title = titleOf(tool);
  return (
    <Table.Row>
      <Table.RowHeader fluid>
        <RecordSummary
          title={title}
          status={
            words(title) !== words(tool.name) && (
              <RecordMeta>{tool.name}</RecordMeta>
            )
          }
          description={
            tool.description && (
              <RecordExcerpt>{tool.description}</RecordExcerpt>
            )
          }
        />
      </Table.RowHeader>
      {COLUMNS.map((name) => {
        const key = switchKey(name, tool);
        const phase = unsettled.get(key)?.phase;
        return (
          <Table.Cell key={name} control>
            <Switch
              ref={(element) => control(key, element)}
              aria-label={t(`${name}.aria`, { tool: title })}
              checked={SWITCHES[name].isOn(tool)}
              disabled={phase !== undefined && phase !== "refused"}
              onCheckedChange={(on) => turn(name, tool, on)}
            >
              <Table.ControlLabel>{t(name)}</Table.ControlLabel>
            </Switch>
          </Table.Cell>
        );
      })}
    </Table.Row>
  );
}
