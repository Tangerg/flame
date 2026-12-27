import * as stylex from "@stylexjs/stylex";
import { useState, type ReactNode } from "react";
import { Disclosure } from "./disclosure";
import { ListRow } from "./panel";
import {
  RecordBody,
  RecordExcerpt,
  RecordHeading,
  RecordMeta,
  RecordSummary,
} from "./records";
import { layout } from "./tokens.stylex";

const styles = stylex.create({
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
  },
});

export interface CommentThreadProps {
  subject: ReactNode;
  status?: ReactNode;
  quote?: ReactNode;
  messages: readonly {
    id: string;
    author: ReactNode;
    time: ReactNode;
    text: string;
    actions?: ReactNode;
  }[];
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
        {quote && <RecordBody as="blockquote">{quote}</RecordBody>}
        <ol role="list" {...stylex.props(styles.messages)}>
          {messages.map(({ id, author, time, text, actions }) => (
            <li key={id} {...stylex.props(styles.message)}>
              <RecordHeading
                title={author}
                status={<RecordMeta>{time}</RecordMeta>}
                actions={actions}
              />
              <RecordBody>{text}</RecordBody>
            </li>
          ))}
        </ol>
        {children}
      </Disclosure>
    </ListRow>
  );
}
