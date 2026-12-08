import {
  keeps,
  type OriginFilter,
  type StatusFilter,
} from "./useMemoryFilters";
import {
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { type Translate } from "@flame/component-sdk";
import { type MethodInputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { Brain, Ellipsis } from "@flame/icons/react";
import {
  Button,
  PanelSection,
  Dropdown,
  Icon,
  Disclosure,
  Facts,
  EmptyState,
  ListRow,
  RecordBody,
  RecordMeta,
  RecordGroup,
  Toolbar,
  handoffFocus,
  Chip,
} from "@flame/ui";
import { MemoryAction } from "./MemoryAction";
import {
  type CommandIntent,
  type MemoryItem,
  type MemoryPage,
  type MutationName,
} from "./types";
import { METHODS } from "./methods";
type RecordCommand = <K extends MutationName>(
  method: K,
  input: MethodInputs[K],
  intent: CommandIntent,
) => void;
export function MemoryReport({
  page,
  pageNumber,
  summary,
  disabled,
  authoring,
  edit,
  remove,
  command,
  search,
  searchElement,
  status,
  origin,
  pinned,
  clearSearchAndFilters,
  feedback,
  resultFocus,
  canRestoreFocus,
  t,
}: {
  page?: MemoryPage;
  pageNumber?: number;
  summary: Ref<HTMLSpanElement>;
  disabled: boolean;
  authoring: boolean;
  edit(item: MemoryItem, opener: HTMLElement): void;
  remove(item: MemoryItem, opener: HTMLElement): void;
  command: RecordCommand;
  search: string;
  searchElement: RefObject<HTMLInputElement | null>;
  status: StatusFilter;
  origin: OriginFilter;
  pinned: boolean;
  clearSearchAndFilters(): void;
  feedback: ReactNode;
  resultFocus: RefObject<HTMLElement | null>;
  canRestoreFocus(): boolean;
  t: Translate;
}) {
  const retiredRow = useRef<HTMLElement>(null);
  const rowRef = useCallback((row: HTMLElement | null) => {
    if (!row) return;
    if (retiredRow.current === row) retiredRow.current = null;
    return () => {
      // At detachment the row can still tell whether it owns focus.
      if (row.contains(row.ownerDocument.activeElement))
        retiredRow.current = row;
    };
  }, []);
  useLayoutEffect(() => {
    const row = retiredRow.current;
    retiredRow.current = null;
    if (!row || row.isConnected || !canRestoreFocus()) return;
    const doc = row.ownerDocument;
    if (doc.activeElement === doc.body)
      handoffFocus(doc.body, searchElement.current);
  });

  const rows = page?.rows ?? [];
  const matching = rows.filter(
    (item) =>
      keeps(status, item.status) &&
      keeps(origin, item.origin) &&
      (!pinned || item.pinned) &&
      `${item.id} ${item.content} ${item.sessionId ?? ""}`
        .toLocaleLowerCase()
        .includes(search.toLocaleLowerCase()),
  );
  return (
    <>
      <PanelSection
        title={t("catalog.title")}
        description={
          page &&
          pageNumber !== undefined && (
            <span id="summary" ref={summary} tabIndex={-1}>
              <RecordMeta>
                {(pageNumber > 1 || Boolean(page.nextCursor)) && (
                  <span>{t("footer.page", { page: pageNumber })}</span>
                )}
                <span>{t("footer.items", { count: rows.length })}</span>
                <span>
                  {t("catalog.pending", {
                    count: rows.filter((item) => item.status === "pending")
                      .length,
                  })}
                </span>
                <span>
                  {t("catalog.active", {
                    count: rows.filter((item) => item.status === "active")
                      .length,
                  })}
                </span>
              </RecordMeta>
            </span>
          )
        }
      >
        {feedback}
        {page && (
          <RecordGroup
            variant="list"
            id="items"
            aria-label={t("catalog.group.label")}
          >
            {!matching.length && (
              <EmptyState
                icon={Brain}
                size="compact"
                title={
                  rows.length
                    ? t("catalog.empty.filtered.title")
                    : t("catalog.empty.none.title")
                }
                action={
                  rows.length ? (
                    <Button
                      onClick={clearSearchAndFilters}
                      variant="tertiary"
                      size="sm"
                    >
                      {t("catalog.empty.filtered.action")}
                    </Button>
                  ) : undefined
                }
              />
            )}
            {matching.map((item) => (
              <ListRow
                key={item.id}
                ref={rowRef}
                data-memory-id={item.id}
                data-status={item.status}
              >
                <RecordBody>{item.content}</RecordBody>
                <Disclosure>
                  <Disclosure.Heading>
                    <Disclosure.Trigger>
                      <RecordMeta>
                        <span>{t("record.details")}</span>
                        {/* Active is the resting state; only review and pinning need a word. */}
                        {item.status === "pending" && (
                          <Chip color="warning">{t("status.pending")}</Chip>
                        )}
                        {item.pinned && <Chip>{t("pinned")}</Chip>}
                      </RecordMeta>
                      <Disclosure.Indicator />
                    </Disclosure.Trigger>
                    <Toolbar label={t("actions.for", { id: item.id })}>
                      {item.status === "pending" ? (
                        <>
                          <MemoryAction
                            result={resultFocus}
                            canRestoreFocus={canRestoreFocus}
                            variant="danger-soft"
                            size="md"
                            disabled={disabled}
                            focusableWhenDisabled
                            onClick={() =>
                              command(
                                METHODS.review,
                                {
                                  id: item.id,
                                  expectedRevision: item.revision,
                                  decision: "reject",
                                },
                                { action: "reject", id: item.id },
                              )
                            }
                          >
                            {t("reject")}
                          </MemoryAction>
                          <MemoryAction
                            result={resultFocus}
                            canRestoreFocus={canRestoreFocus}
                            variant="tertiary"
                            size="md"
                            disabled={disabled}
                            focusableWhenDisabled
                            onClick={() =>
                              command(
                                METHODS.review,
                                {
                                  id: item.id,
                                  expectedRevision: item.revision,
                                  decision: "approve",
                                },
                                { action: "approve", id: item.id },
                              )
                            }
                          >
                            {t("approve")}
                          </MemoryAction>
                        </>
                      ) : (
                        <>
                          <Button
                            disabled={disabled || authoring}
                            focusableWhenDisabled
                            onClick={(event) => edit(item, event.currentTarget)}
                            variant="tertiary"
                            size="md"
                          >
                            {t("edit.action")}
                          </Button>
                          <MemoryMenu
                            item={item}
                            disabled={disabled}
                            authoring={authoring}
                            result={resultFocus}
                            command={command}
                            remove={remove}
                            t={t}
                          />
                        </>
                      )}
                    </Toolbar>
                  </Disclosure.Heading>
                  <Disclosure.Content>
                    <Disclosure.Body>
                      <Facts
                        values={[
                          [t("fact.id"), item.id],
                          [t("fact.scope"), t(`scope.${item.scope}`)],
                          [
                            t("fact.origin"),
                            item.origin === "auto"
                              ? t("origin.auto")
                              : t("origin.user"),
                          ],
                          [t("fact.session"), item.sessionId || undefined],
                          [t("fact.day"), item.day || undefined],
                        ]}
                      />
                    </Disclosure.Body>
                  </Disclosure.Content>
                </Disclosure>
              </ListRow>
            ))}
          </RecordGroup>
        )}
      </PanelSection>
    </>
  );
}

function MemoryMenu({
  item,
  disabled,
  authoring,
  result,
  command,
  remove,
  t,
}: {
  item: MemoryItem;
  disabled: boolean;
  authoring: boolean;
  result: RefObject<HTMLElement | null>;
  command: RecordCommand;
  remove(item: MemoryItem, opener: HTMLElement): void;
  t: Translate;
}) {
  const [selectedCommand, setSelectedCommand] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const label = t("actions.more", { id: item.id });
  return (
    <Dropdown>
      <Button
        ref={trigger}
        aria-label={label}
        disabled={disabled}
        variant="ghost"
        isIconOnly
      >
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
                return result.current ?? true;
              }
            : undefined
        }
      >
        <Dropdown.Menu>
          <Dropdown.Item
            onClick={() => {
              setSelectedCommand(true);
              command(
                METHODS.update,
                {
                  id: item.id,
                  expectedRevision: item.revision,
                  pinned: !item.pinned,
                },
                { action: item.pinned ? "unpin" : "pin", id: item.id },
              );
            }}
          >
            {item.pinned ? t("action.unpin") : t("action.pin")}
          </Dropdown.Item>
          <Dropdown.Item
            variant="danger"
            disabled={authoring}
            onClick={() => remove(item, trigger.current!)}
          >
            {t("action.delete")}
          </Dropdown.Item>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
