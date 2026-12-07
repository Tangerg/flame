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
  type ComponentContext,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  DiffFilePath,
  Disclosure,
  Icon,
  IconButton,
  Metadata,
  Popover,
  Select,
  TextArea,
  TextField,
  type DiffLineRange,
} from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import type { WorkspaceRef } from "@flame/runtime-client/wire";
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
  notes,
  onNotes,
  onRemoveLast,
}: {
  ref: Ref<(lines: DiffLineRange) => void>;
  context: ComponentContext;
  t: Translate;
  workspace: WorkspaceRef;
  source?: ReviewSource;
  notes: readonly ReviewNote[];
  onNotes(notes: readonly ReviewNote[]): void;
  onRemoveLast(): void;
}) {
  const [open, setOpen] = useState(false);
  const [editor, setEditor] = useState<Editor>();
  const [invalidRange, setInvalidRange] = useState(false);
  const [pending, setPending] = useState(false);
  const [stale, setStale] = useState<ReadonlySet<string>>();
  const [error, setError] = useState<string>();
  const operation = useRef<AbortController>(undefined);
  const transfer = useRef<() => void>(undefined);
  const text = useRef<HTMLTextAreaElement>(null);
  const lineInput = useRef<HTMLInputElement>(null);
  const addFile = useRef<HTMLButtonElement>(null);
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
    if (!source || transfer.current) return;
    setInvalidRange(false);
    setEditor((current) =>
      current?.text.trim() ? current : editorFor(source, lines),
    );
    setOpen(true);
  });

  function changeOpen(next: boolean) {
    if (next) {
      if (transfer.current) return;
      if (!editor && source && notes.length === 0) setEditor(editorFor(source));
    } else {
      operation.current?.abort();
      setPending(false);
      setStale(undefined);
      setError(undefined);
    }
    setOpen(next);
  }

  function updateNotes(next: readonly ReviewNote[]) {
    setStale(undefined);
    setError(undefined);
    onNotes(next);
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
    updateNotes([
      ...notes,
      {
        id: crypto.randomUUID(),
        source: editor.source,
        lines,
        text: editor.text.trim(),
      },
    ]);
    setEditor(undefined);
    requestAnimationFrame(() => addFile.current?.focus());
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
            context.runtime
              .workspace(workspace)
              .diff.get({ ...query, format: "visual" }, signal),
          ),
        ));
      if (signal.aborted) return;
      if (!stale && verified.size) {
        setStale(verified);
        return;
      }
      const reference = {
        label,
        text: reviewReference(workspace, notes, verified),
      };
      transfer.current = () => {
        if (context.signal.aborted) return;
        try {
          if (!context.composer?.addReference(reference)) {
            throw new Error(t("review.draftUnavailable"));
          }
          updateNotes([]);
          setEditor(undefined);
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
    <Popover.Root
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
      <Popover.Trigger
        aria-label={label}
        title={label}
        render={
          <Button
            ref={trigger}
            variant="ghost"
            size={notes.length ? "sm" : "icon-sm"}
          />
        }
      >
        <Icon glyph={MessageText} size="sm" />
        {notes.length || null}
      </Popover.Trigger>
      <Popover.Content
        aria-label={name}
        initialFocus={text}
        side="bottom"
        align="end"
        sideOffset={6}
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
              size="sm"
              required
              value={editor.text}
              onChange={(event) =>
                setEditor({ ...editor, text: event.target.value })
              }
            />
            {!editor.lines && editor.source.rendered.file.hunks.length > 0 && (
              <Disclosure title={t("review.chooseLines")}>
                <div style={{ display: "grid", gap: layout.controlGap }}>
                  <Select
                    value={editor.side}
                    label={t("review.side")}
                    size="sm"
                    options={[
                      { value: "after", label: t("review.after") },
                      { value: "before", label: t("review.before") },
                    ]}
                    onValueChange={(side) => {
                      setInvalidRange(false);
                      setEditor({ ...editor, side });
                    }}
                  />
                  <TextField
                    ref={lineInput}
                    name="review-lines"
                    aria-label={t("review.chooseLines")}
                    aria-describedby={invalidRange ? rangeErrorId : undefined}
                    size="sm"
                    value={editor.range}
                    placeholder="12–15"
                    invalid={invalidRange}
                    onChange={(event) => {
                      setInvalidRange(false);
                      setEditor({ ...editor, range: event.target.value });
                    }}
                  />
                  {invalidRange && (
                    <Metadata id={rangeErrorId} role="alert">
                      {t("review.invalidLines")}
                    </Metadata>
                  )}
                </div>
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
                  setEditor(undefined);
                  setInvalidRange(false);
                  if (!notes.length) changeOpen(false);
                }}
              >
                {t("review.cancel")}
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
                setEditor(editorFor(source));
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
                <div style={{ flex: 1, minWidth: 0, overflowWrap: "anywhere" }}>
                  <Metadata>
                    <DiffFilePath path={note.source.file.path} />
                    {note.lines && <span> · {rangeLabel(t, note.lines)}</span>}
                  </Metadata>
                  <p style={{ whiteSpace: "pre-wrap", margin: 0 }}>
                    {note.text}
                  </p>
                  {stale?.has(note.id) && (
                    <Metadata>{t("review.stale")}</Metadata>
                  )}
                </div>
                <IconButton
                  icon={X}
                  size="sm"
                  aria-label={t("review.remove", {
                    file: note.source.file.path,
                  })}
                  disabled={pending}
                  onClick={() => {
                    updateNotes(notes.filter((item) => item.id !== note.id));
                    if (notes.length === 1 && !source) {
                      onRemoveLast();
                    } else {
                      (
                        addFile.current ??
                        text.current ??
                        trigger.current
                      )?.focus();
                    }
                  }}
                />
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
            size="sm"
            variant="primary"
            pending={pending}
            onClick={() => void toComposer()}
          >
            {t(stale?.size ? "review.attachOriginal" : "review.attach")}
          </Button>
        )}
      </Popover.Content>
    </Popover.Root>
  );
}
