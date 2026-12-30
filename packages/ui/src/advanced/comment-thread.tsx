import * as stylex from "@stylexjs/stylex";
import { useState, type ReactNode } from "react";
import { Disclosure } from "../basic/disclosure";
import { HeadingLevel } from "../heading-level";
import { ListRow } from "../basic/list-row";
import {
  RecordBody,
  RecordExcerpt,
  RecordHeading,
  RecordMeta,
  RecordSummary,
} from "../basic/records";
import { layout } from "../tokens.stylex";

const styles = stylex.create({
  thread: {
    display: "grid",
    gap: layout.fieldGap,
    gridTemplateColumns: "minmax(0, 1fr)",
  },
  messages: {
    display: "grid",
    gap: layout.fieldGap,
    gridTemplateColumns: "minmax(0, 1fr)",
    padding: 0,
    margin: 0,
    listStyleType: "none",
  },
  message: {
    display: "flex",
    flexDirection: "column",
    gap: layout.labelGap,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
});

export interface CommentListProps {
  messages: readonly {
    id: string;
    author: ReactNode;
    time: ReactNode;
    text: string;
    actions?: ReactNode;
  }[];
  renderText?(text: string): ReactNode;
}

export function CommentList({ messages, renderText }: CommentListProps) {
  if (!messages.length) return null;
  return (
    <ol role="list" {...stylex.props(styles.messages)}>
      {messages.map(({ id, author, time, text, actions }) => (
        <li key={id} {...stylex.props(styles.message)}>
          <RecordHeading
            title={author}
            status={<RecordMeta>{time}</RecordMeta>}
            actions={actions}
          />
          {renderText ? (
            <HeadingLevel>{renderText(text)}</HeadingLevel>
          ) : (
            <RecordBody>{text}</RecordBody>
          )}
        </li>
      ))}
    </ol>
  );
}

export interface CommentThreadProps {
  subject: ReactNode;
  status?: ReactNode;
  quote?: ReactNode;
  messages: CommentListProps["messages"];
  defaultOpen?: boolean;
  children?: ReactNode;
}

export function CommentThread({
  subject,
  status,
  quote,
  messages,
  defaultOpen = false,
  children,
}: CommentThreadProps) {
  const [open, setOpen] = useState(defaultOpen);
  const first = messages[0];
  if (!first) return null;
  return (
    <ListRow>
      <Disclosure
        open={open}
        onOpenChange={setOpen}
        summary={
          <RecordSummary
            title={subject}
            status={status}
            time={!open && messages.at(-1)?.time}
            description={!open && <RecordExcerpt>{first.text}</RecordExcerpt>}
          />
        }
      >
        <div {...stylex.props(styles.thread)}>
          {quote && <RecordBody as="blockquote">{quote}</RecordBody>}
          <CommentList messages={messages} />
          {children}
        </div>
      </Disclosure>
    </ListRow>
  );
}
