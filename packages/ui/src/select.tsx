import * as stylex from "@stylexjs/stylex";
import {
  useLayoutEffect,
  useRef,
  type ComponentPropsWithRef,
  type Ref,
  type RefObject,
} from "react";
import { ChevronDown, Check } from "@flame/icons/react";
import { Select as SelectPrimitive } from "@base-ui/react/select";
import { FIELD_SIZE, FIELD_SURFACE, MENU_SURFACE } from "./control-surface";
import { Button } from "./button";
import { Icon } from "./font-scale";
import { FLOATING_LAYER, FLOATING_PANEL } from "./floating-surface";
import {
  useHiddenPopupRelease,
  useHiddenRootRetirement,
} from "./popup-visibility";
import { color, space, type } from "./tokens.stylex";

const styles = stylex.create({
  popup: {
    overflow: "auto",
    maxHeight: "var(--available-height)",
    minWidth: "var(--anchor-width)",
    maxWidth: "min(var(--available-width), calc(100dvw - var(--spacing) * 8))",
    overscrollBehavior: "contain",
  },
  item: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s3,
    minWidth: 0,
    whiteSpace: "normal",
    overflowWrap: "anywhere",
  },
  value: { minWidth: 0, flex: "1 1 auto", overflowWrap: "anywhere" },
  valueWithDetail: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    justifyContent: "space-between",
    columnGap: space.s2,
    overflowWrap: "break-word",
  },
  detail: { color: color.fgMuted },
  // The selected mark uses the accent ink every menu check uses.
  indicator: { flexShrink: 0, color: color.accentText },
  trigger: {
    marginInlineStart: {
      default: 0,
      ":first-child": "calc(-1 * var(--field-hang, 0px))",
    },
    justifySelf: "stretch",
    width: "auto",
    // A hanging trigger keeps its column's end edge, as a hanging TextField does.
    maxWidth: {
      default: "100%",
      ":first-child": "calc(100% + var(--field-hang, 0px))",
    },
    height: "auto",
    whiteSpace: "normal",
    textAlign: "start",
    overflowWrap: "anywhere",
    justifyContent: "space-between",
    gap: space.s3,
  },
});

export interface SelectOption<T extends string = string> {
  value: T;
  label: string;
  detail?: string;
  title?: string;
  disabled?: boolean;
}

function SelectOptionText({ label, detail }: Pick<SelectOption, "label" | "detail">) {
  if (!detail) return label;
  return (
    <span {...stylex.props(styles.valueWithDetail)}>
      <span>{label}</span>{" "}
      <span {...stylex.props(styles.detail, type.uiXs)}>{detail}</span>
    </span>
  );
}

export function Select<T extends string>({
  value,
  onValueChange,
  options,
  label,
  placeholder = label,
  id,
  disabled,
  focusableWhenDisabled,
  invalid,
  "aria-describedby": describedBy,
  size = "md",
  ref,
}: {
  value: T | null;
  onValueChange: (value: T) => void;
  options: readonly SelectOption<T>[];
  label: string;
  placeholder?: string;
  id?: string;
  disabled?: boolean;
  focusableWhenDisabled?: boolean;
  invalid?: boolean;
  "aria-describedby"?: string;
  size?: "sm" | "md" | "lg";
  ref?: Ref<HTMLButtonElement>;
}) {
  const trigger = useRef<HTMLButtonElement>(null);
  const detached = useRef(false);
  const retirement = useHiddenRootRetirement<
    SelectPrimitive.Root.Actions,
    SelectPrimitive.Root.OpenChangeEventDetails
  >({});
  const { visible, portalRef } = useHiddenPopupRelease();
  const selectedOption = options.find((option) => option.value === value);
  return (
    <SelectPrimitive.Root
      items={options}
      value={value}
      disabled={disabled}
      onValueChange={(next) => {
        if (next !== null) onValueChange(next as T);
      }}
      {...retirement}
    >
      <SelectPrimitive.Trigger
        ref={trigger}
        render={
          <Button
            ref={ref}
            variant="bare"
            size={size}
            focusableWhenDisabled={focusableWhenDisabled}
            styles={[
              FIELD_SURFACE.face,
              FIELD_SURFACE.trigger,
              FIELD_SIZE[size],
              styles.trigger,
            ]}
          />
        }
        // Base UI drops a disabled trigger from the tab order; keep the focusable Button reachable.
        {...(disabled && focusableWhenDisabled ? { tabIndex: 0 } : {})}
        id={id}
        aria-label={label}
        title={selectedOption?.title}
        aria-invalid={invalid || undefined}
        data-field-control=""
        aria-describedby={describedBy}
      >
        <SelectPrimitive.Value
          placeholder={value === null ? placeholder : undefined}
          {...stylex.props(styles.value)}
        >
          {selectedOption?.detail ? <SelectOptionText {...selectedOption} /> : undefined}
        </SelectPrimitive.Value>
        <SelectPrimitive.Icon>
          <Icon glyph={ChevronDown} size="xs" />
        </SelectPrimitive.Icon>
      </SelectPrimitive.Trigger>
      <SelectPrimitive.Portal ref={portalRef}>
        <SelectPrimitive.Positioner
          {...stylex.props(FLOATING_LAYER)}
          sideOffset={4}
          alignItemWithTrigger={false}
          render={(props, state) => (
            <SelectAnchor
              {...props}
              open={state.open}
              anchorHidden={state.anchorHidden}
              detached={detached}
              actionsRef={retirement.actionsRef}
            />
          )}
        >
          <SelectPrimitive.Popup
            finalFocus={() => {
              if (!visible) return false;
              const doc = trigger.current?.ownerDocument;
              const active = doc?.activeElement;
              if (
                active &&
                active !== doc?.body &&
                active !== trigger.current &&
                !portalRef.current?.contains(active)
              )
                return false;
              if (!detached.current) return true;
              for (
                let owner = trigger.current?.parentElement;
                owner;
                owner = owner.parentElement
              ) {
                const overflow = getComputedStyle(owner).overflowY;
                if (
                  owner.tabIndex >= 0 &&
                  (overflow === "auto" || overflow === "scroll") &&
                  owner.scrollHeight > owner.clientHeight
                )
                  return owner;
              }
              return false;
            }}
            className={
              stylex.props(
                FLOATING_PANEL,
                MENU_SURFACE.content,
                styles.popup,
                type.uiMd,
              ).className
            }
          >
            {options.map((option) => (
              <SelectPrimitive.Item
                key={option.value}
                value={option.value}
                disabled={option.disabled}
                title={option.title}
                {...stylex.props(MENU_SURFACE.item, styles.item)}
              >
                <SelectPrimitive.ItemText {...stylex.props(styles.value)}>
                  <SelectOptionText {...option} />
                </SelectPrimitive.ItemText>
                <SelectPrimitive.ItemIndicator
                  {...stylex.props(styles.indicator)}
                >
                  <Icon glyph={Check} size="xs" />
                </SelectPrimitive.ItemIndicator>
              </SelectPrimitive.Item>
            ))}
          </SelectPrimitive.Popup>
        </SelectPrimitive.Positioner>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  );
}

function SelectAnchor({
  open,
  anchorHidden,
  detached,
  actionsRef,
  ...props
}: ComponentPropsWithRef<"div"> & {
  open: boolean;
  anchorHidden: boolean;
  detached: RefObject<boolean>;
  actionsRef: RefObject<SelectPrimitive.Root.Actions | null>;
}) {
  // Base UI's zero-opacity positioning frame still carries the closed pass's clipping data.
  const positioned = props.style?.opacity !== 0;
  useLayoutEffect(() => {
    if (!open || !positioned) return;
    detached.current = anchorHidden;
    if (anchorHidden) actionsRef.current?.close();
  }, [open, positioned, anchorHidden, detached, actionsRef]);
  return (
    <div {...props} hidden={props.hidden || (positioned && anchorHidden)} />
  );
}
