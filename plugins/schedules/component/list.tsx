import { useRef, type ReactNode } from "react";
import {
  problemText,
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { CalendarClock, Ellipsis } from "@flame/icons/react";
import {
  Button,
  Disclosure,
  Dropdown,
  EmptyState,
  Facts,
  formatMoment,
  Icon,
  ListRow,
  Notice,
  RecordBody,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  Switch,
} from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { effortName } from "./effort";
import { nameOf, type Schedule } from "./fields";
import { METHODS } from "./methods";
import { foreignZone, repeatInZone } from "./repeat";
import type { Filters } from "./useFilters";
import type { SchedulesState, Task } from "./useSchedules";

interface ListProps {
  schedules: SchedulesState;
  /** Names the project of a schedule where several are listed. */
  projectOf(item: Schedule): string | undefined;
  context: WorkbenchContext;
  locale: string;
  /** What came of the last command, beside the schedule it was about. */
  feedback: { id: string; notice: ReactNode } | undefined;
  open(task: Task, opener: HTMLElement): void;
  t: Translate;
}

export function ScheduleList({
  items,
  shown,
  filters,
  ...row
}: ListProps & {
  items: readonly Schedule[];
  shown: readonly Schedule[];
  filters: Filters;
}) {
  const { t } = row;
  if (!shown.length)
    return (
      <EmptyState
        icon={CalendarClock}
        size="compact"
        title={t(items.length ? "empty.filtered" : "empty.none")}
        action={
          items.length > 0 && (
            <Button variant="tertiary" size="sm" onClick={filters.clear}>
              {t("common.clearFilters")}
            </Button>
          )
        }
      />
    );
  return (
    <RecordGroup variant="list">
      {shown.map((item) => (
        <ScheduleRow key={item.id} {...row} item={item} />
      ))}
    </RecordGroup>
  );
}

function ScheduleRow({
  item,
  schedules: { unanswered, sent, enable, run },
  projectOf,
  context,
  locale,
  feedback,
  open,
  t,
}: ListProps & { item: Schedule }) {
  const menu = useRef<HTMLButtonElement>(null);
  const session = useSessionOpener(context, t);
  const name = nameOf(item);
  const more = t("actions.more", { name });
  const { nextRunAt, latestRun, latestRefusal, modelSelection } = item;
  const project = projectOf(item);
  const starting =
    sent?.id === item.id &&
    sent.method === METHODS.runNow &&
    !sent.problem &&
    !sent.sessionId;
  return (
    <ListRow>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            <RecordSummary
              title={
                item.title || (
                  <RecordExcerpt lines={1}>{item.instructions}</RecordExcerpt>
                )
              }
              status={starting && <RecordMeta>{t("run.starting")}</RecordMeta>}
              description={
                <RecordMeta>
                  <span>{repeatInZone(item, locale, t)}</span>
                  {nextRunAt !== undefined && (
                    <time dateTime={nextRunAt}>
                      {t("next", { time: formatMoment(locale, nextRunAt) })}
                    </time>
                  )}
                  {project && <span>{project}</span>}
                </RecordMeta>
              }
            />
            <Disclosure.Indicator />
          </Disclosure.Trigger>
          <Switch
            aria-label={t("enable", { name })}
            checked={nextRunAt !== undefined}
            disabled={unanswered}
            onCheckedChange={(enabled) => enable(item, enabled)}
          />
          <Dropdown>
            <Button ref={menu} aria-label={more} variant="ghost" isIconOnly>
              <Icon glyph={Ellipsis} />
            </Button>
            <Dropdown.Popover placement="bottom end" aria-label={more}>
              <Dropdown.Menu>
                <Dropdown.Item disabled={unanswered} onClick={() => run(item)}>
                  {t("run.now")}
                </Dropdown.Item>
                <Dropdown.Item
                  disabled={unanswered}
                  onClick={() => open({ kind: "edit", item }, menu.current!)}
                >
                  {t("common.edit")}
                </Dropdown.Item>
                {latestRun && session.open && (
                  <Dropdown.Item
                    onClick={() => session.open?.(latestRun.sessionId)}
                  >
                    {t("run.last")}
                  </Dropdown.Item>
                )}
                <Dropdown.Item
                  variant="danger"
                  disabled={unanswered}
                  onClick={() => open({ kind: "delete", item }, menu.current!)}
                >
                  {t("common.delete")}
                </Dropdown.Item>
              </Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <RecordBody>{item.instructions}</RecordBody>
            <Facts
              values={[
                [
                  t("fact.lastRun"),
                  latestRun && (
                    <time dateTime={latestRun.firedAt}>
                      {formatMoment(locale, latestRun.firedAt)}
                    </time>
                  ),
                ],
                [t("field.project"), project],
                [t("field.folder"), item.cwd || t("folder.default")],
                [
                  t("field.model"),
                  modelSelection.model
                    ? `${providerDisplayName(modelSelection.provider)} · ${modelSelection.model}`
                    : t("model.default"),
                ],
                [
                  t("field.effort"),
                  modelSelection.reasoningEffort &&
                    effortName(modelSelection.reasoningEffort, t),
                ],
                [
                  t("field.timeZone"),
                  foreignZone(item.timeZone, locale) &&
                    item.timeZone.replaceAll("_", " "),
                ],
              ]}
            />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      {feedback?.id === item.id
        ? feedback.notice
        : latestRefusal && (
            <Notice
              status="warning"
              title={t("run.refused", {
                time: formatMoment(locale, latestRefusal.firedAt),
              })}
            >
              {problemText(latestRefusal, t)}
            </Notice>
          )}
      {session.failure && (
        <Notice status="warning">{session.failure.text}</Notice>
      )}
    </ListRow>
  );
}
