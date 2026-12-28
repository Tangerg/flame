import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  Button,
  Input,
  LatestButton,
  ReaderDialog,
  ReadingList,
  RecordBody,
  RecordMeta,
  useReadingState,
} from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  reader: { position: "relative", display: "flex", minWidth: 0, height: "min(15rem, 58dvh)" },
  entry: {
    display: "grid",
    gridTemplateColumns: "max-content minmax(0,1fr)",
    alignItems: "baseline",
    gap: layout.contentGap,
    paddingBlock: space.s2_5,
    paddingInline: space.s2,
    fontVariantNumeric: "tabular-nums",
  },
  tools: {
    display: "flex",
    gap: layout.controlGap,
    alignItems: "center",
    justifyContent: "space-between",
  },
  draft: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr) auto",
    gap: layout.controlGap,
    alignItems: "center",
  },
});

function journal(text: string) {
  return text.split("\n\n").map((entry) => {
    const split = entry.indexOf("\n");
    return { time: entry.slice(0, split), body: entry.slice(split + 1) };
  });
}
type Entry = ReturnType<typeof journal>[number];
function byTime(entry: Entry) {
  return entry.time;
}

function note({ time, body }: Entry) {
  return (
    <div {...stylex.props(styles.entry)}>
      <RecordMeta>{time}</RecordMeta>
      <RecordBody>{body}</RecordBody>
    </div>
  );
}

export function ReadingListExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const earlier = variant === views.earlier.id;
  const entries = journal(copy.readerJournal);
  const [count, setCount] = useState(5);
  const [reader, follow] = useReadingState();
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <div {...stylex.props(styles.tools)}>
        <Button
          variant="tertiary"
          disabled={count === entries.length}
          focusableWhenDisabled
          onClick={() => {
            setCount(count + 1);
            observe(earlier ? "prepend" : "append", count + 1);
          }}
        >
          {earlier ? copy.showEarlier : copy.nextReading}
        </Button>
        <LatestButton inline reader={reader} label={copy.latestText} />
      </div>
      <div {...stylex.props(styles.reader)}>
        <ReadingList
          label={copy.readerTitle}
          data={earlier ? entries.slice(-count) : entries.slice(0, count)}
          initialPlace={earlier ? { below: count - 1, offset: 0 } : undefined}
          keyExtractor={byTime}
          renderItem={note}
          onFollowChange={follow}
          maintainScrollAtEndThreshold={0}
        />
      </div>
    </div>
  );
}

export function LatestButtonExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const entries = journal(copy.readerJournal);
  const latest = entries.at(-1)!;
  const draftVisible = variant === views.inline.id;
  const hasAction = variant === views.latestAction.id;
  const [reader, follow] = useReadingState();
  const [open, setOpen] = useState(false);
  const origin = useRef<HTMLButtonElement>(null);
  const draft = useRef<HTMLInputElement>(null);
  const jump = (
    <LatestButton
      reader={reader}
      label={copy.latestText}
      inline={draftVisible || hasAction}
      action={
        hasAction
          ? {
              label: copy.openLatest,
              open(trigger) {
                origin.current = trigger;
                setOpen(true);
                observe("open", latest.time);
              },
            }
          : undefined
      }
      preserveFocus={(trigger) => trigger.ownerDocument.activeElement === draft.current}
    />
  );
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <div {...stylex.props(styles.reader)}>
        <ReadingList
          label={copy.readerTitle}
          data={entries}
          initialPlace={{ below: entries.length - 1, offset: 0 }}
          keyExtractor={byTime}
          renderItem={note}
          onFollowChange={follow}
        />
        {!draftVisible && !hasAction && jump}
      </div>
      {hasAction && jump}
      {draftVisible && (
        <div {...stylex.props(styles.draft)}>
          <Input ref={draft} aria-label={copy.composeText} placeholder={copy.messagePrompt} />
          {jump}
        </div>
      )}
      <ReaderDialog
        open={open}
        title={copy.readerTitle}
        source={latest.time}
        closeLabel={copy.close}
        finalFocus={origin}
        onClose={() => setOpen(false)}
      >
        {latest.body}
      </ReaderDialog>
    </div>
  );
}
