import { Trash } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Button } from "../basic/button";
import { ButtonPrimitive } from "../basic/button-primitive";
import { Icon } from "../basic/font-scale";
import { bequeathFocus } from "../focus";
import { isImeKey } from "../keyboard";
import { TextArea } from "../basic/text-field";
import {
  color,
  font,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  // A renderer places notes among source lines, whose text styles would reach them.
  place: {
    boxSizing: "border-box",
    width: "100%",
    maxWidth: "42rem",
    paddingInline: space.s2,
    paddingBlock: space.s1_5,
    color: color.foreground,
    fontFamily: font.sans,
    fontWeight: weight.regular,
    lineHeight: leading.body,
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    textAlign: "start",
  },
  card: {
    "--review-approach": {
      default: 1,
      "@media (hover: hover)": {
        default: 1,
        ":not(:hover, :has(:focus-visible))": 0,
      },
    },
    display: "flex",
    alignItems: "start",
    gap: space.s1,
    borderRadius: radius.lg,
    outline: {
      default: "none",
      ":has(> :focus-visible)": "var(--focus-ring)",
    },
    outlineOffset: "var(--focus-inset-offset)",
    backgroundColor: {
      default: surface.surfaceSecondary,
      ":hover": { default: null, "@media (hover: hover)": surface.hover },
    },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  text: {
    display: "grid",
    flex: 1,
    gap: space.s0_5,
    minWidth: 0,
    paddingInline: space.s3,
    paddingBlock: space.s2,
    borderWidth: 0,
    borderRadius: "inherit",
    color: "inherit",
    backgroundColor: "transparent",
    font: "inherit",
    textAlign: "start",
    outline: "none",
  },
  written: { whiteSpace: "pre-wrap" },
  detail: { color: color.muted },
  remove: {
    flexShrink: 0,
    margin: space.s1,
    opacity: "var(--review-approach)",
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  editor: {
    display: "grid",
    minWidth: 0,
    gridTemplateColumns: "minmax(0, 1fr)",
    borderRadius: radius.lg,
    outline: {
      default: "none",
      ":has(> textarea:focus-visible)": "var(--focus-ring)",
    },
    outlineOffset: "var(--focus-inset-offset)",
    backgroundColor: surface.card,
    boxShadow: "var(--surface-shadow), var(--shadow-raised, 0 0 transparent)",
  },
  field: {
    "--field-fill": "transparent",
    "--field-hover-fill": "transparent",
    "--field-focus-fill": "transparent",
    "--field-control-shadow": "0 0 transparent",
    "--field-focus-shadow": "0 0 transparent",
    boxSizing: "border-box",
    width: "100%",
    maxHeight: "16lh",
    paddingInline: space.s3,
    paddingBlock: space.s2,
    resize: "none",
    fontFamily: font.sans,
    lineHeight: leading.body,
  },
  footer: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "end",
    gap: space.s1_5,
    padding: space.s1_5,
    paddingInlineStart: space.s3,
  },
  about: { flex: "1 1 auto", minWidth: 0, color: color.muted },
  buttons: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "end",
    gap: space.s1_5,
  },
});

/** A note under the lines it is about. Pressing it takes the note up again. */
export function ReviewNote({
  detail,
  removal,
  takesFocus,
  onEdit,
  children,
}: {
  /** What the note is about, when its place does not say so. */
  detail?: ReactNode;
  /** For a note that its reader may take away. */
  removal?: { label: string; remove(): void };
  /** Asked when the note appears, which may be the reader scrolling back to it. */
  takesFocus(): boolean;
  onEdit(note: HTMLElement): void;
  children: string;
}) {
  const note = useRef<HTMLButtonElement>(null);
  const appears = useRef(takesFocus);
  useLayoutEffect(() => {
    if (appears.current()) note.current?.focus({ preventScroll: true });
  }, []);
  return (
    <div data-slot="review-note" {...stylex.props(styles.place, type.uiMd)}>
      <div {...stylex.props(styles.card)}>
        <ButtonPrimitive
          ref={note}
          onClick={(event) => onEdit(event.currentTarget)}
          {...stylex.props(styles.text)}
        >
          {detail && (
            <span {...stylex.props(styles.detail, type.uiSm)}>{detail}</span>
          )}
          <span {...stylex.props(styles.written)}>{children}</span>
        </ButtonPrimitive>
        {removal && (
          <span {...stylex.props(styles.remove)}>
            <Tooltip.Button
              aria-label={removal.label}
              variant="ghost"
              size="sm"
              isIconOnly
              onClick={removal.remove}
            >
              <Icon glyph={Trash} />
            </Tooltip.Button>
          </span>
        )}
      </div>
    </div>
  );
}

/** Writes a note in the place where it will stay. */
export function ReviewNoteEditor({
  detail,
  text,
  savedText = "",
  labels,
  isPending = false,
  disabled = false,
  takesFocus,
  onTextChange,
  onSave,
  onCancel,
}: {
  detail?: ReactNode;
  /** What the field starts with. The field then owns what is written in it. */
  text: string;
  savedText?: string;
  labels: { field: string; placeholder: string; save: string; cancel: string };
  /** The note is being saved. The editor stays for the answer. */
  isPending?: boolean;
  /** It cannot be saved yet, though more can be written. */
  disabled?: boolean;
  /** Asked when the editor appears, as for a note. */
  takesFocus(): boolean;
  onTextChange(text: string): void;
  onSave(text: string): void;
  onCancel(): void;
}) {
  const [written, setWritten] = useState(text);
  const form = useRef<HTMLFormElement>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const appears = useRef(takesFocus);
  const id = useId();
  const unsavable = disabled || isPending || !written.trim();

  useLayoutEffect(() => {
    if (!appears.current()) return;
    const input = field.current;
    input?.focus({ preventScroll: true });
    input?.setSelectionRange(input.value.length, input.value.length);
    // The renderer makes room for the note once it knows its height.
    const frame = requestAnimationFrame(() =>
      form.current?.scrollIntoView({ block: "nearest" }),
    );
    return () => cancelAnimationFrame(frame);
  }, []);

  function save() {
    if (!unsavable) onSave(written.trim());
  }

  return (
    <div
      ref={bequeathFocus}
      data-slot="review-note"
      {...stylex.props(styles.place, type.uiMd)}
    >
      <form
        ref={form}
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
        onKeyDown={(event) => {
          if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
          const closes =
            event.key === "Escape" && written === savedText && !isPending;
          const saves =
            event.key === "Enter" && (event.metaKey || event.ctrlKey);
          event.stopPropagation();
          if (!closes && !saves) return;
          event.preventDefault();
          if (closes) {
            onCancel();
          } else {
            save();
          }
        }}
        {...stylex.props(styles.editor)}
      >
        <TextArea
          ref={field}
          id={id}
          name="review-note"
          rows={2}
          aria-label={labels.field}
          placeholder={labels.placeholder}
          readOnly={isPending}
          value={written}
          onChange={(event) => {
            setWritten(event.target.value);
            onTextChange(event.target.value);
          }}
          {...stylex.props(styles.field, type.uiMd)}
        />
        <div {...stylex.props(styles.footer)}>
          {detail && (
            <span {...stylex.props(styles.about, type.uiSm)}>{detail}</span>
          )}
          <div {...stylex.props(styles.buttons)}>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              disabled={isPending}
              onClick={onCancel}
            >
              {labels.cancel}
            </Button>
            <Button
              type="submit"
              size="sm"
              variant="primary"
              disabled={unsavable && !isPending}
              isPending={isPending}
            >
              {labels.save}
            </Button>
          </div>
        </div>
      </form>
    </div>
  );
}
