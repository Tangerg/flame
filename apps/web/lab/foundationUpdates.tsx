import {
  Button,
  ContentDialog,
  DialogPresence,
  RecordBody,
  StatusDot,
  Switch,
  UpdateFeed,
  useFocusReturn,
  type FeedEntry,
  type StatusDotState,
} from "@flame/ui";
import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function StatusDotExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const states: readonly [StatusDotState, string][] = [
    ["idle", copy.ready],
    ["running", copy.progress],
    ["warning", copy.feedWaiting],
    ["success", copy.feedFinished],
    ["danger", copy.feedReported],
  ];
  if (variant === views.wrappedStatus.id) {
    return <StatusDot state="warning">{copy.feedLongState}</StatusDot>;
  }
  return (
    <div {...stylex.props(styles.row)}>
      {states.map(([state, label]) =>
        variant === views.dots.id ? (
          <StatusDot key={state} state={state} label={label} />
        ) : (
          <StatusDot key={state} state={state}>
            {label}
          </StatusDot>
        ),
      )}
    </div>
  );
}

export function UpdateFeedExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [enabled, setEnabled] = useState(true);
  const [opened, setOpened] = useState<"note" | "settings">();
  const [finished, setFinished] = useState(false);
  const [read, setRead] = useState<readonly string[]>([]);
  const [cleared, setCleared] = useState(false);
  const { openedFrom, finalFocus } = useFocusReturn();
  const open = (origin: HTMLElement, place: "settings" | "note") => {
    openedFrom(origin);
    setOpened(place);
    observe("open", place);
  };
  const operations: FeedEntry[] = [];
  const notices: FeedEntry[] = [];
  const grouped = variant === views.grouped.id;
  const preview = grouped || variant === views.running.id;
  if (preview && (!cleared || !finished)) {
    operations.push({
      id: "preview",
      title: finished ? copy.feedPreview : copy.progress,
      state: finished ? "success" : "running",
    });
  }
  if (grouped && !cleared) {
    operations.push({
      id: "note",
      title: copy.bankPier,
      detail: copy.feedResult,
      state: "success",
      action: { label: copy.feedOpen, onOpen: (origin) => open(origin, "note") },
    });
    notices.push(
      { id: "photo", title: copy.unreadablePhoto, time: "09:10", state: "danger" },
      { id: "draft", title: copy.saved, time: "08:45", read: true },
    );
  }
  if (variant === views.scrolling.id && !cleared) {
    for (let i = 0; i < 12; i++) {
      notices.push({
        id: String(i),
        title: i === 0 ? copy.feedLongState : copy.bankPier + " · " + (12 - i),
        detail:
          i === 0
            ? "field-notes/morning-observations/riverbank/photographs/footbridge.jpg"
            : undefined,
        state: i === 0 ? "warning" : "idle",
        time: "10:" + String(53 - i * 3),
      });
    }
  }
  const withRead = (item: FeedEntry) => ({ ...item, read: item.read || read.includes(item.id) });
  return (
    <>
      <div {...stylex.props(styles.row)}>
        <UpdateFeed
          labels={{
            title: copy.notifications,
            trigger: (count) =>
              count === 0
                ? copy.notifications
                : count === 1
                  ? copy.feedSingle
                  : copy.feedPlural.replace("{n}", String(count)),
            read: copy.feedRead,
            markRead: copy.feedMark,
            clear: copy.feedClear,
            empty: copy.feedEmpty,
          }}
          settings={{ label: copy.feedSettings, onOpen: (origin) => open(origin, "settings") }}
          groups={[
            { id: "operations", title: copy.feedProgress, entries: operations.map(withRead) },
            { id: "notices", entries: notices.map(withRead) },
          ]}
          onRead={(id) => {
            setRead([...read, id]);
            observe("read", id);
          }}
          onClear={() => {
            setCleared(true);
            observe("clear", true);
          }}
        />
        {variant === views.running.id && !finished ? (
          <Button
            variant="tertiary"
            onClick={() => {
              setFinished(true);
              observe("finish", true);
            }}
          >
            {copy.feedComplete}
          </Button>
        ) : (
          variant !== views.empty.id && (
            <Button
              variant="tertiary"
              onClick={() => {
                setFinished(false);
                setRead([]);
                setCleared(false);
                observe("reset", true);
              }}
            >
              {copy.reset}
            </Button>
          )
        )}
      </div>
      <DialogPresence>
        {opened && (
          <ContentDialog
            open
            title={opened === "note" ? copy.bankPier : copy.feedSettings}
            closeLabel={copy.close}
            finalFocus={finalFocus}
            onClose={() => setOpened(undefined)}
          >
            {opened === "note" ? (
              <RecordBody>{copy.readerBody}</RecordBody>
            ) : (
              <Switch
                checked={enabled}
                onCheckedChange={(checked) => {
                  setEnabled(checked);
                  observe("notifications", checked);
                }}
              >
                {copy.enableNotifications}
              </Switch>
            )}
          </ContentDialog>
        )}
      </DialogPresence>
    </>
  );
}
