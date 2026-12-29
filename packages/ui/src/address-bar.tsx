import {
  ArrowLeft,
  ArrowRight,
  Globe,
  RotateRight,
  SquareStop,
  X,
} from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type ReactNode, type Ref } from "react";
import { Button } from "./button";
import { Dropdown } from "./dropdown";
import { useFocusExit } from "./focus";
import { Icon } from "./font-scale";
import { Form, FormField } from "./form";
import { isImeKey } from "./keyboard";
import { Metadata, Toolbar } from "./panel";
import { useSharedRef } from "./shared-ref";
import { SplitButton } from "./split-button";
import { Input } from "./text-field";
import { Tooltip } from "./tooltip";
import { color, layout, space, type } from "./tokens.stylex";

const styles = stylex.create({
  bar: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: layout.controlGap,
    minWidth: 0,
    width: "100%",
  },
  start: {
    width: "min(100%, 30rem)",
    boxSizing: "border-box",
    padding: space.s1,
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    justifyContent: "flex-end",
    gap: layout.controlGap,
    minWidth: 0,
  },
  field: { flex: "1 1 15rem", minWidth: 0 },
  launch: {
    position: "relative",
    display: "flex",
    alignItems: "center",
    minWidth: 0,
  },
  mark: {
    position: "absolute",
    insetInlineStart: space.s3,
    pointerEvents: "none",
    color: color.muted,
  },
  url: { paddingInlineStart: space.s9 },
  detail: { color: color.foregroundFaint },
  item: { display: "grid", gap: space.s0_5, paddingBlock: space.s1 },
  running: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    minWidth: 0,
  },
  input: { flex: "1 1 0", minWidth: 0 },
  go: { flexShrink: 0, whiteSpace: "nowrap" },
  form: { gap: layout.controlGap },
});

interface AddressControls {
  title: string;
  back: { label: string; onClick?(): void };
  forward: { label: string; onClick?(): void };
  reload: { label: string; onClick(): void };
  stop?: { label: string; onClick(): void };
  close: { label: string; ref?: Ref<HTMLButtonElement>; onClick(): void };
  tools?: ReactNode;
}

export type AddressBarProps = {
  ref?: Ref<HTMLInputElement>;
  label: string;
  placeholder: string;
  value: string;
  onValueChange(value: string): void;
  onRevert?(): void;
  error?: ReactNode;
  feedback?: ReactNode;
  isPending?: boolean;
  submitLabel: string;
  onSubmit(): void;
} & (
  | { controls: AddressControls; alternate?: never }
  | {
      controls?: never;
      alternate?: {
        menuLabel: string;
        label: string;
        detail: string;
        onSelect(): void;
      };
    }
);

function Navigation({
  title,
  back,
  forward,
  reload,
  stop,
  tools,
}: AddressControls) {
  const refresh = stop ?? reload;
  return (
    <Toolbar label={title}>
      <Metadata>
        <bdi>{title}</bdi>
      </Metadata>
      <Tooltip.Button
        size="sm"
        variant="ghost"
        isIconOnly
        aria-label={back.label}
        disabled={!back.onClick}
        onClick={back.onClick}
      >
        <Icon glyph={ArrowLeft} />
      </Tooltip.Button>
      <Tooltip.Button
        size="sm"
        variant="ghost"
        isIconOnly
        aria-label={forward.label}
        disabled={!forward.onClick}
        onClick={forward.onClick}
      >
        <Icon glyph={ArrowRight} />
      </Tooltip.Button>
      <Tooltip.Button
        size="sm"
        variant="ghost"
        isIconOnly
        aria-label={refresh.label}
        onClick={refresh.onClick}
      >
        <Icon glyph={stop ? X : RotateRight} />
      </Tooltip.Button>
      {tools}
    </Toolbar>
  );
}

export function AddressBar({
  ref,
  label,
  placeholder,
  value,
  onValueChange,
  onRevert,
  error,
  feedback,
  isPending,
  submitLabel,
  onSubmit,
  controls,
  alternate,
}: AddressBarProps) {
  const address = useRef<HTMLInputElement>(null);
  const restore = useRef(false);
  const recover = useFocusExit(() => {
    restore.current = true;
  });
  useLayoutEffect(() => {
    if (!restore.current) return;
    restore.current = false;
    const target = address.current;
    if (
      target &&
      target.ownerDocument.activeElement === target.ownerDocument.body
    )
      target.focus();
  });
  const blocked = isPending || (!!controls && !value.trim());
  const field = (
    <Input
      ref={useSharedRef(address, ref)}
      fullWidth
      aria-label={label}
      placeholder={placeholder}
      inputMode="url"
      autoCapitalize="none"
      autoCorrect="off"
      autoComplete="off"
      spellCheck={false}
      readOnly={!controls && isPending}
      onKeyDown={(event) => {
        if (
          event.defaultPrevented ||
          event.key !== "Escape" ||
          !onRevert ||
          event.currentTarget.readOnly ||
          isImeKey(event.nativeEvent)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        onRevert();
      }}
      value={value}
      onChange={(event) => onValueChange(event.currentTarget.value)}
      {...stylex.props(!controls && styles.url)}
    />
  );
  return (
    <div
      data-slot="address-bar"
      {...stylex.props(styles.bar, !controls && styles.start)}
    >
      <Form
        {...stylex.props(styles.form)}
        onSubmit={(event) => {
          event.preventDefault();
          if (!blocked) onSubmit();
        }}
      >
        {controls ? (
          <FormField error={error}>
            <div ref={recover} {...stylex.props(styles.running)}>
              <div {...stylex.props(styles.input)}>{field}</div>
              <Button
                type="submit"
                size="sm"
                variant="ghost"
                isPending={isPending}
                disabled={blocked}
                {...stylex.props(styles.go)}
              >
                {submitLabel}
              </Button>
              <Tooltip.Button
                ref={controls.close.ref}
                size="sm"
                variant="ghost"
                isIconOnly
                aria-label={controls.close.label}
                onClick={controls.close.onClick}
              >
                <Icon glyph={SquareStop} />
              </Tooltip.Button>
            </div>
          </FormField>
        ) : (
          <div ref={recover} {...stylex.props(styles.row)}>
            <div {...stylex.props(styles.field)}>
              <FormField error={error}>
                <div {...stylex.props(styles.launch)}>
                  {field}
                  <Icon
                    glyph={Globe}
                    size="sm"
                    {...stylex.props(styles.mark)}
                  />
                </div>
              </FormField>
            </div>
            <SplitButton
              type="submit"
              variant="primary"
              isPending={isPending}
              disabled={blocked}
              menuLabel={alternate?.menuLabel ?? submitLabel}
              menu={
                alternate && (
                  <Dropdown.Item
                    textValue={alternate.label}
                    onAfterClose={() => {
                      address.current?.focus({ preventScroll: true });
                      alternate.onSelect();
                    }}
                  >
                    <span {...stylex.props(styles.item, type.uiSm)}>
                      {alternate.label}
                      <span {...stylex.props(styles.detail, type.uiXs)}>
                        {alternate.detail}
                      </span>
                    </span>
                  </Dropdown.Item>
                )
              }
            >
              {submitLabel}
            </SplitButton>
          </div>
        )}
        {feedback}
      </Form>
      {controls && <Navigation {...controls} />}
    </div>
  );
}
