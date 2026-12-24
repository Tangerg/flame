import { useRef, useState, type Ref, type RefObject } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Ellipsis } from "@flame/icons/react";
import {
  Button,
  Dropdown,
  Icon,
  ListRow,
  Notice,
  RecordBody,
  RecordMeta,
  Toolbar,
  useCopy,
  vocab,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { MemoryAction } from "./MemoryAction";
import { METHODS } from "./methods";
import { type MemoryItem, type RecordCommand } from "./types";

const ROW = { gridTemplateColumns: "minmax(0, 1fr) auto" };
const FOOT = {
  gridColumn: "1 / -1",
  display: "flex",
  flexWrap: "wrap",
  alignItems: "center",
  justifyContent: "space-between",
  gap: token.layout.controlGap,
} as const;

export interface MemoryRowProps {
  context: WorkbenchContext;
  item: MemoryItem;
  disabled: boolean;
  authoring: boolean;
  command: RecordCommand;
  edit(item: MemoryItem, opener: HTMLElement): void;
  remove(item: MemoryItem, opener: HTMLElement): void;
  resultFocus: RefObject<HTMLElement | null>;
  canRestoreFocus(): boolean;
  date: Intl.DateTimeFormat;
  t: Translate;
}

// Names a row's controls by what it says, cut short enough to listen to.
function spokenName(content: string) {
  const line = content.replace(/\s+/gu, " ").trim();
  return line.length > 60 ? `${line.slice(0, 60).trimEnd()}…` : line;
}

export function MemoryRow({
  ref,
  ...props
}: MemoryRowProps & { ref: Ref<HTMLElement> }) {
  const { item, disabled, command, resultFocus, canRestoreFocus, date, t } =
    props;
  const { open, failure } = useSessionOpener(
    props.context,
    t("session.missing"),
  );
  const name = spokenName(item.content);
  return (
    <ListRow ref={ref} data-memory-id={item.id} style={ROW}>
      <RecordBody>{item.content}</RecordBody>
      <span {...stylex.props(vocab.firstLine)}>
        <MemoryMenu {...props} name={name} openSession={open} />
      </span>
      <div style={FOOT}>
        <RecordMeta>
          {item.pinned && <span>{t("pinned")}</span>}
          <span>{t(`origin.${item.origin}`)}</span>
          <time dateTime={item.updatedAt}>
            {date.format(new Date(item.updatedAt))}
          </time>
        </RecordMeta>
        {item.status === "pending" && (
          <Toolbar label={t("actions.for", { name })}>
            {(["reject", "approve"] as const).map((decision) => (
              <MemoryAction
                key={decision}
                result={resultFocus}
                canRestoreFocus={canRestoreFocus}
                variant={decision === "approve" ? "tertiary" : "ghost"}
                disabled={disabled}
                focusableWhenDisabled
                onClick={() =>
                  command(
                    METHODS.review,
                    {
                      id: item.id,
                      expectedRevision: item.revision,
                      decision,
                    },
                    { action: decision },
                  )
                }
              >
                {t(decision)}
              </MemoryAction>
            ))}
          </Toolbar>
        )}
      </div>
      {failure && (
        <Notice status="warning" style={{ gridColumn: "1 / -1" }}>
          {failure.text}
        </Notice>
      )}
    </ListRow>
  );
}

function MemoryMenu({
  item,
  name,
  disabled,
  authoring,
  command,
  edit,
  remove,
  openSession,
  resultFocus,
  t,
}: MemoryRowProps & {
  name: string;
  openSession: ((sessionId: string) => void) | undefined;
}) {
  const [selectedCommand, setSelectedCommand] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const copyId = useCopy(item.id, t("action.copyId"));
  const label = t("actions.more", { name });
  const saved = item.status === "active";
  return (
    <Dropdown>
      <Button ref={trigger} aria-label={label} variant="ghost" isIconOnly>
        <Icon glyph={Ellipsis} />
      </Button>
      <Dropdown.Popover
        placement="bottom end"
        aria-label={label}
        finalFocus={
          selectedCommand
            ? () => {
                // Settlement can finish before the popup closes; selection owns this handoff.
                setSelectedCommand(false);
                return resultFocus.current ?? true;
              }
            : undefined
        }
      >
        <Dropdown.Menu>
          {saved && (
            <>
              <Dropdown.Item
                disabled={disabled || authoring}
                onClick={() => edit(item, trigger.current!)}
              >
                {t("action.edit")}
              </Dropdown.Item>
              <Dropdown.Item
                disabled={disabled}
                onClick={() => {
                  setSelectedCommand(true);
                  command(
                    METHODS.update,
                    {
                      id: item.id,
                      expectedRevision: item.revision,
                      pinned: !item.pinned,
                    },
                    { action: item.pinned ? "unpin" : "pin" },
                  );
                }}
              >
                {item.pinned ? t("action.unpin") : t("action.pin")}
              </Dropdown.Item>
            </>
          )}
          {item.sessionId && openSession && (
            <Dropdown.Item onClick={() => openSession(item.sessionId)}>
              {t("action.openSession")}
            </Dropdown.Item>
          )}
          <Dropdown.Item onClick={() => void copyId()}>
            {t("action.copyId")}
          </Dropdown.Item>
          {saved && (
            <Dropdown.Item
              variant="danger"
              disabled={disabled || authoring}
              onClick={() => remove(item, trigger.current!)}
            >
              {t("action.delete")}
            </Dropdown.Item>
          )}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
