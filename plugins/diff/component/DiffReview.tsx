import { readVisualDiff } from "./visualDiff";

import {
  type FormEvent,
  type Ref,
  useEffect,
  useId,
  useImperativeHandle,
  useRef,
  useState,
} from "react";
import { MessageText, X } from "@flame/icons/react";
import {
  failureText,
  type WorkspaceComponentContext,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  DiffFilePath,
  Disclosure,
  Icon,
  Metadata,
  Popover,
  Select,
  TextArea,
  type DiffLineRange,
  Tooltip,
  Input,
  ListBox,
} from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import {
  readLineRange,
  reviewReference,
  staleReviewNotes,
  type ReviewNote,
  type ReviewSource,
} from "./reviewFeedback";

type Side = DiffLineRange["side"];
type Editor = {
  source: ReviewSource;
  lines?: DiffLineRange;
  range: string;
  side: Side;
  text: string;
};

export interface ReviewDraft {
  editor?: Editor;
  notes: readonly ReviewNote[];
}

export function hasReviewInput(editor?: Editor): boolean {
  return Boolean(editor?.text.trim() || editor?.range.trim());
}

function rangeLabel(t: Translate, { side, start, end }: DiffLineRange) {
  return t(`review.line.${side}`, {
    line: start === end ? start : `${start}–${end}`,
  });
}

function editorFor(source: ReviewSource, lines?: DiffLineRange): Editor {
  return { source, lines, range: "", side: "after", text: "" };
}

export function DiffReview({
  ref,
  context,
  t,
  workspace,
  source,
  draft,
  onDraft,
  onRetire,
}: {
  ref: Ref<(lines: DiffLineRange) => void>;
  context: WorkspaceComponentContext<"changes">;
  t: Translate;
  workspace: { workspaceId: string; hostPath: string };
  source?: ReviewSource;
  draft: ReviewDraft;
  onDraft(draft: ReviewDraft): void;
  onRetire(): void;
}) {
  const { editor, notes } = draft;
  const [open, setOpen] = useState(false);
  const [invalidRange, setInvalidRange] = useState(false);
  const [pending, setPending] = useState(false);
  const [stale, setStale] = useState<ReadonlySet<string>>();
  const [error, setError] = useState<string>();
  const operation = useRef<AbortController>(undefined);
  const transfer = useRef<() => void>(undefined);
  const text = useRef<HTMLTextAreaElement>(null);
  const lineInput = useRef<HTMLInputElement>(null);
  const addFile = useRef<HTMLButtonElement>(null);
  const attach = useRef<HTMLButtonElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const textId = useId();
  const rangeErrorId = useId();
  const name = t("review.title");
  const label = notes.length
    ? t("review.count", { count: notes.length })
    : name;

  useEffect(
    () => () => {
      operation.current?.abort();
      transfer.current = undefined;
    },
    [],
  );
  useImperativeHandle(ref, () => (lines) => {
    if (!source || operation.current || transfer.current) return;
    if (!hasReviewInput(editor)) {
      setInvalidRange(false);
      edit(editorFor(source, lines));
    }
    setOpen(true);
  });

  function edit(next?: Editor) {
    onDraft({ ...draft, editor: next });
  }

  function changeOpen(next: boolean) {
    if (next) {
      if (transfer.current) return;
      if (!hasReviewInput(editor) && source && notes.length === 0) {
        edit(editorFor(source));
      }
    } else {
      operation.current?.abort();
      setPending(false);
      setInvalidRange(false);
      setStale(undefined);
      setError(undefined);
      if (editor && !hasReviewInput(editor)) {
        edit();
        if (notes.length === 0 && !source) onRetire();
      }
    }
    setOpen(next);
  }

  function updateDraft(next: ReviewDraft) {
    setStale(undefined);
    setError(undefined);
    onDraft(next);
  }

  function focusSavedNotes() {
    requestAnimationFrame(() => (addFile.current ?? attach.current)?.focus());
  }

  function addNote(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editor || !editor.text.trim() || pending) return;
    const lines =
      editor.lines ??
      (editor.range.trim()
        ? readLineRange(editor.source, editor.side, editor.range)
        : undefined);
    if (!lines && editor.range.trim()) {
      setInvalidRange(true);
      lineInput.current?.focus();
      return;
    }
    updateDraft({
      notes: [
        ...notes,
        {
          id: crypto.randomUUID(),
          source: editor.source,
          lines,
          text: editor.text.trim(),
        },
      ],
    });
    focusSavedNotes();
  }

  async function toComposer() {
    if (!notes.length || operation.current) return;
    const controller = new AbortController();
    const signal = AbortSignal.any([context.signal, controller.signal]);
    operation.current = controller;
    setPending(true);
    setError(undefined);
    try {
      const verified =
        stale ??
        (await context.track(() =>
          staleReviewNotes(notes, (query) =>
            readVisualDiff(
              context.runtime,
              workspace.workspaceId,
              query,
              signal,
            ),
          ),
        ));
      if (signal.aborted) return;
      if (!stale && verified.size) {
        setStale(verified);
        return;
      }
      const reference = {
        label,
        text: reviewReference(workspace.hostPath, notes, verified),
      };
      transfer.current = () => {
        if (context.signal.aborted) return;
        try {
          if (!context.composer?.addReference(reference)) {
            throw new Error(t("review.draftUnavailable"));
          }
          updateDraft({ notes: [] });
        } catch (cause) {
          setError(failureText(cause, t("review.draftUnavailable")));
          setOpen(true);
        }
      };
      setOpen(false);
    } catch (cause) {
      if (!signal.aborted)
        setError(failureText(cause, t("review.checkFailed")));
    } finally {
      operation.current = undefined;
      if (!signal.aborted) setPending(false);
    }
  }

  return (
    <Popover
      open={open}
      onOpenChange={changeOpen}
      onOpenChangeComplete={(next) => {
        const deliver = transfer.current;
        if (next || !deliver) return;
        // The host preserves modal focus while the review dialog is still active.
        requestAnimationFrame(() => {
          if (transfer.current !== deliver) return;
          transfer.current = undefined;
          deliver();
        });
      }}
    >
      <Button
        ref={trigger}
        variant="ghost"
        size="sm"
        isIconOnly={!notes.length}
        aria-label={label}
        title={label}
      >
        <Icon glyph={MessageText} size="sm" />
        {notes.length || null}
      </Button>
      <Popover.Content
        placement="bottom end"
        aria-label={name}
        initialFocus={text}
        style={{
          display: "grid",
          gap: layout.contentGap,
          width: "min(23rem, var(--available-width))",
          maxHeight: "min(28rem, var(--available-height))",
          overflowY: "auto",
          overscrollBehavior: "contain",
          padding: space.s3,
        }}
      >
        <Popover.Dialog>
          {editor ? (
            <form
              onSubmit={addNote}
              style={{ display: "grid", gap: layout.controlGap }}
            >
              <Metadata>
                <DiffFilePath path={editor.source.file.path} />
                {editor.lines && <span> · {rangeLabel(t, editor.lines)}</span>}
              </Metadata>
              <label htmlFor={textId}>
                <Metadata>{t("review.comment")}</Metadata>
              </label>
              <TextArea
                ref={text}
                id={textId}
                name="review-comment"
                required
                value={editor.text}
                onChange={(event) =>
                  edit({ ...editor, text: event.target.value })
                }
              />
              {!editor.lines &&
                editor.source.rendered.file.hunks.length > 0 && (
                  <Disclosure defaultOpen={Boolean(editor.range.trim())}>
                    <Disclosure.Heading>
                      <Disclosure.Trigger>
                        {t("review.chooseLines")}
                        <Disclosure.Indicator />
                      </Disclosure.Trigger>
                    </Disclosure.Heading>
                    <Disclosure.Content>
                      <Disclosure.Body>
                        <div
                          style={{ display: "grid", gap: layout.controlGap }}
                        >
                          <Select
                            value={editor.side}
                            onValueChange={(side) => {
                              if (side === null) return;
                              setInvalidRange(false);
                              edit({ ...editor, side });
                            }}
                            items={[
                              { value: "after", label: t("review.after") },
                              { value: "before", label: t("review.before") },
                            ]}
                          >
                            <Select.Trigger aria-label={t("review.side")}>
                              <Select.Value />
                              <Select.Indicator />
                            </Select.Trigger>
                            <Select.Popover>
                              <ListBox>
                                {(option) => (
                                  <ListBox.Item
                                    id={option.value}
                                    textValue={option.label}
                                    disabled={option.disabled}
                                  >
                                    {option.label}
                                    <ListBox.ItemIndicator />
                                  </ListBox.Item>
                                )}
                              </ListBox>
                            </Select.Popover>
                          </Select>
                          <Input
                            ref={lineInput}
                            name="review-lines"
                            aria-label={t("review.chooseLines")}
                            aria-describedby={
                              invalidRange ? rangeErrorId : undefined
                            }
                            value={editor.range}
                            placeholder="12–15"
                            onChange={(event) => {
                              setInvalidRange(false);
                              edit({
                                ...editor,
                                range: event.target.value,
                              });
                            }}
                            aria-invalid={invalidRange || undefined}
                          />
                          {invalidRange && (
                            <Metadata id={rangeErrorId} role="alert">
                              {t("review.invalidLines")}
                            </Metadata>
                          )}
                        </div>
                      </Disclosure.Body>
                    </Disclosure.Content>
                  </Disclosure>
                )}
              <div
                style={{
                  display: "flex",
                  flexWrap: "wrap",
                  justifyContent: "end",
                  gap: layout.controlGap,
                }}
              >
                <Button
                  size="sm"
                  variant="ghost"
                  type="button"
                  onClick={() => {
                    edit();
                    setInvalidRange(false);
                    if (notes.length === 0) {
                      setOpen(false);
                      if (!source) onRetire();
                    } else {
                      focusSavedNotes();
                    }
                  }}
                >
                  {t("review.discard")}
                </Button>
                <Button size="sm" variant="primary" type="submit">
                  {t("review.add")}
                </Button>
              </div>
            </form>
          ) : (
            source && (
              <Button
                ref={addFile}
                size="sm"
                variant="ghost"
                disabled={pending}
                onClick={() => {
                  edit(editorFor(source));
                  requestAnimationFrame(() => text.current?.focus());
                }}
              >
                {t("review.addFile")}
              </Button>
            )
          )}
          {notes.length > 0 && (
            <ul
              aria-label={label}
              style={{
                display: "grid",
                gap: layout.controlGap,
                padding: 0,
                margin: 0,
                listStyle: "none",
              }}
            >
              {notes.map((note) => (
                <li
                  key={note.id}
                  style={{
                    display: "flex",
                    alignItems: "start",
                    gap: layout.controlGap,
                    minWidth: 0,
                  }}
                >
                  <div
                    style={{ flex: 1, minWidth: 0, overflowWrap: "anywhere" }}
                  >
                    <Metadata>
                      <DiffFilePath path={note.source.file.path} />
                      {note.lines && (
                        <span> · {rangeLabel(t, note.lines)}</span>
                      )}
                    </Metadata>
                    <p style={{ whiteSpace: "pre-wrap", margin: 0 }}>
                      {note.text}
                    </p>
                    {stale?.has(note.id) && (
                      <Metadata>{t("review.stale")}</Metadata>
                    )}
                  </div>
                  <Tooltip>
                    <Button
                      aria-label={t("review.remove", {
                        file: note.source.file.path,
                      })}
                      disabled={pending}
                      onClick={() => {
                        updateDraft({
                          ...draft,
                          notes: notes.filter((item) => item.id !== note.id),
                        });
                        if (notes.length === 1 && !source && !editor) {
                          onRetire();
                        } else {
                          (
                            addFile.current ??
                            text.current ??
                            attach.current ??
                            trigger.current
                          )?.focus();
                        }
                      }}
                      variant="ghost"
                      isIconOnly
                      size="sm"
                    >
                      <Icon glyph={X} size="sm" />
                    </Button>
                    <Tooltip.Content>
                      {t("review.remove", {
                        file: note.source.file.path,
                      })}
                    </Tooltip.Content>
                  </Tooltip>
                </li>
              ))}
            </ul>
          )}
          {error && <Metadata role="alert">{error}</Metadata>}
          {stale?.size ? (
            <Metadata role="status">{t("review.staleHelp")}</Metadata>
          ) : null}
          {notes.length > 0 && !editor && (
            <Button
              ref={attach}
              onClick={() => void toComposer()}
              variant="primary"
              size="sm"
              isPending={pending}
            >
              {t(stale?.size ? "review.attachOriginal" : "review.attach")}
            </Button>
          )}
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
