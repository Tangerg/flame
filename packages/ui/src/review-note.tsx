import { Trash } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Button } from "./button";
import { ButtonPrimitive } from "./button-primitive";
import { Icon } from "./font-scale";
import { isImeKey } from "./keyboard";
import { TextArea } from "./text-field";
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
} from "./tokens.stylex";
import { Tooltip } from "./tooltip";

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
    borderRadius: radius.lg,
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
    fieldSizing: "content",
    fontFamily: font.sans,
    lineHeight: leading.body,
  },
  footer: {
    display: "flex",
    alignItems: "center",
    justifyContent: "end",
    gap: space.s1_5,
    padding: space.s1_5,
    paddingInlineStart: space.s3,
  },
  about: { flex: 1, minWidth: 0, color: color.muted },
});

/** A note under the lines it is about. Pressing it takes the note up again. */
export function ReviewNote({
  detail,
  removeLabel,
  takesFocus,
  onEdit,
  onRemove,
  children,
}: {
  /** What the note is about, when its place does not say so. */
  detail?: ReactNode;
  removeLabel: string;
  /** Asked when the note appears, which may be the reader scrolling back to it. */
  takesFocus(): boolean;
  onEdit(): void;
  onRemove(): void;
  children: string;
}) {
  const note = useRef<HTMLButtonElement>(null);
  const appears = useRef(takesFocus);
  useLayoutEffect(() => {
    if (appears.current())
      note.current?.focus({ preventScroll: true, focusVisible: false });
  }, []);
  return (
    <div data-slot="review-note" {...stylex.props(styles.place, type.uiMd)}>
      <div {...stylex.props(styles.card)}>
        <ButtonPrimitive
          ref={note}
          onClick={onEdit}
          {...stylex.props(styles.text)}
        >
          {detail && (
            <span {...stylex.props(styles.detail, type.uiSm)}>{detail}</span>
          )}
          <span {...stylex.props(styles.written)}>{children}</span>
        </ButtonPrimitive>
        <span {...stylex.props(styles.remove)}>
          <Tooltip.Button
            aria-label={removeLabel}
            variant="ghost"
            size="sm"
            isIconOnly
            onClick={onRemove}
          >
            <Icon glyph={Trash} size="sm" />
          </Tooltip.Button>
        </span>
      </div>
    </div>
  );
}

/** Writes a note in the place where it will stay. */
export function ReviewNoteEditor({
  detail,
  text,
  labels,
  takesFocus,
  onTextChange,
  onSave,
  onCancel,
}: {
  detail?: ReactNode;
  /** What the field starts with. The field then owns what is written in it. */
  text: string;
  labels: { field: string; placeholder: string; save: string; cancel: string };
  /** Asked when the editor appears, as for a note. */
  takesFocus(): boolean;
  onTextChange(text: string): void;
  onSave(text: string): void;
  onCancel(): void;
}) {
  const [started] = useState(text);
  const [written, setWritten] = useState(text);
  const form = useRef<HTMLFormElement>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const appears = useRef(takesFocus);
  const id = useId();
  const blank = !written.trim();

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
    if (!blank) onSave(written.trim());
  }

  return (
    <div data-slot="review-note" {...stylex.props(styles.place, type.uiMd)}>
      <form
        ref={form}
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
        onKeyDown={(event) => {
          if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
          // Nothing written is lost to a key: only an untouched note closes on Escape.
          const closes = event.key === "Escape" && written === started;
          const saves =
            event.key === "Enter" && (event.metaKey || event.ctrlKey);
          event.stopPropagation();
          if (!closes && !saves) return;
          event.preventDefault();
          if (closes) onCancel();
          else save();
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
          value={written}
          onChange={(event) => {
            setWritten(event.target.value);
            onTextChange(event.target.value);
          }}
          {...stylex.props(styles.field, type.uiMd)}
        />
        <div {...stylex.props(styles.footer)}>
          <span {...stylex.props(styles.about, type.uiSm)}>{detail}</span>
          <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
            {labels.cancel}
          </Button>
          <Button type="submit" size="sm" variant="primary" disabled={blank}>
            {labels.save}
          </Button>
        </div>
      </form>
    </div>
  );
}
