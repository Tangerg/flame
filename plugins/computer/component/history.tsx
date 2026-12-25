import { failureText, type Translate } from "@flame/component-sdk";
import { Refresh } from "@flame/icons/react";
import {
  Button,
  Callout,
  Disclosure,
  EmptyState,
  Icon,
  ListRow,
  PanelSection,
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  Toolbar,
  Tooltip,
  SkeletonList,
  SkeletonText,
} from "@flame/ui";
import { Outcome } from "./result";
import { type ComputerView, commandLabel } from "./controls";

export function ConsoleHistory({
  state,
  dateTime,
  t,
}: {
  state: Pick<
    ComputerView,
    | "history"
    | "result"
    | "loadHistory"
    | "inspect"
    | "closeInspection"
    | "page"
  >;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const hasPrevious = Boolean(state.history?.cursors.length);
  const entries = state.history?.value?.entries ?? [];
  return (
    <PanelSection
      title={t("history.title")}
      actions={
        <Tooltip.Button
          aria-label={t("history.refresh")}
          disabled={state.history?.loading}
          onClick={() => void state.loadHistory()}
          variant="ghost"
          isIconOnly
        >
          <Icon glyph={Refresh} />
        </Tooltip.Button>
      }
    >
      {state.history?.loading && !state.history.value && (
        <SkeletonList label={t("common.loading")} />
      )}
      {state.history?.error !== undefined && (
        <div role="alert">
          <RecordBody>{failureText(state.history.error, t)}</RecordBody>
        </div>
      )}
      {state.history?.value && !entries.length && (
        <EmptyState title={t("history.empty")} align="start" />
      )}
      <RecordGroup variant="list" hidden={!entries.length}>
        {entries.map((entry) => {
          const result =
            state.result?.id === entry.id ? state.result : undefined;
          return (
            <ListRow key={entry.id}>
              <Disclosure
                open={result !== undefined}
                onOpenChange={(open) => {
                  if (open) void state.inspect(entry.id);
                  else state.closeInspection();
                }}
              >
                <Disclosure.Heading>
                  <Disclosure.Trigger>
                    <RecordSummary
                      title={commandLabel(entry.method, t)}
                      description={
                        <time dateTime={entry.admittedAt}>
                          {dateTime.format(new Date(entry.admittedAt))}
                        </time>
                      }
                      status={
                        !entry.settled && (
                          <RecordMeta tone="warning">
                            {t("history.unknown")}
                          </RecordMeta>
                        )
                      }
                    />
                    <Disclosure.Indicator />
                  </Disclosure.Trigger>
                  {result && (
                    <Tooltip.Button
                      aria-label={t("result.refresh")}
                      focusableWhenDisabled
                      disabled={result.loading}
                      onClick={() => void state.inspect(entry.id)}
                      variant="ghost"
                      isIconOnly
                    >
                      <Icon glyph={Refresh} />
                    </Tooltip.Button>
                  )}
                </Disclosure.Heading>
                <Disclosure.Content>
                  <Disclosure.Body>
                    {result && (
                      <RecordGroup
                        role="region"
                        aria-label={t("result.title")}
                        aria-busy={result.loading}
                      >
                        {result.loading && !result.value && (
                          <SkeletonText label={t("common.loading")} />
                        )}
                        {result.error !== undefined && (
                          <div role="alert">
                            {result.value && (
                              <Callout kind="warning">
                                {t("result.stale")}
                              </Callout>
                            )}
                            <RecordBody>
                              {failureText(result.error, t)}
                            </RecordBody>
                          </div>
                        )}
                        {result.value && (
                          <Outcome
                            record={result.value}
                            t={t}
                            dateTime={dateTime}
                          />
                        )}
                      </RecordGroup>
                    )}
                  </Disclosure.Body>
                </Disclosure.Content>
              </Disclosure>
            </ListRow>
          );
        })}
      </RecordGroup>
      {(hasPrevious || state.history?.value?.next) && (
        <Toolbar label={t("history.pages")}>
          <Button
            disabled={!hasPrevious || state.history?.loading}
            onClick={() => void state.page("previous")}
            variant="ghost"
          >
            {t("common.previousPage")}
          </Button>
          <Button
            disabled={!state.history?.value?.next || state.history.loading}
            onClick={() => void state.page("next")}
            variant="ghost"
          >
            {t("common.nextPage")}
          </Button>
        </Toolbar>
      )}
    </PanelSection>
  );
}
