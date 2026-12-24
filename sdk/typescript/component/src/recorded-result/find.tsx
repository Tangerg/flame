import * as token from "@flame/ui/tokens.stylex";
import type { CSSProperties, KeyboardEvent, ReactNode, RefObject } from "react";
import { X } from "@flame/icons/react";
import { isImeKey, SearchField, Button, Tooltip, Icon } from "@flame/ui";
import type { Translate } from "@flame/component-sdk";
import { frameInset } from "./frame";

export const findBar: CSSProperties = {
  display: "flex",
  minWidth: 0,
  paddingInline: `${frameInset} ${token.space.s1_5}`,
  paddingBlockEnd: token.layout.labelGap,
  fontFamily: token.font.sans,
  fontSize: token.fontSize.uiSm,
  lineHeight: token.leading.body,
};

export function isFindShortcut(event: KeyboardEvent) {
  return (
    !event.defaultPrevented &&
    !isImeKey(event.nativeEvent) &&
    (event.metaKey || event.ctrlKey) &&
    event.key.toLowerCase() === "f"
  );
}

export function containsQuery(text: string, query: string) {
  return text.toLocaleLowerCase().includes(query.toLocaleLowerCase());
}

// Repeating Find on the already-focused field fires no focus-in, so every
// explicit entry also asks the containing scroller to reveal the field.
export function enterFind(field: HTMLElement | null) {
  if (!field) return;
  field.focus({ preventScroll: true });
  field.scrollIntoView({
    block: "nearest",
    inline: "nearest",
    behavior: "instant",
  });
}

export function FindField({
  t,
  label,
  fieldLabel,
  value,
  fieldRef,
  status,
  onChange,
  onClose,
  onEnter,
}: {
  t: Translate;
  label: string;
  fieldLabel: string;
  value: string;
  fieldRef: RefObject<HTMLInputElement | null>;
  status?: ReactNode;
  onChange: (value: string) => void;
  onClose: () => void;
  onEnter?: (backward: boolean) => void;
}) {
  return (
    // Find is a bounded task: Escape closes it even over a query, so the
    // close runs in capture before the field's own clear-on-Escape.
    <div
      role="search"
      aria-label={label}
      onKeyDownCapture={(event) => {
        if (
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent)
        )
          return;
        event.preventDefault();
        onClose();
      }}
      onKeyDown={(event) => {
        if (!isFindShortcut(event)) return;
        event.preventDefault();
        event.stopPropagation();
        enterFind(fieldRef.current);
      }}
      style={{
        display: "flex",
        flex: "1 1 14rem",
        alignItems: "center",
        gap: token.layout.controlGap,
        minWidth: 0,
      }}
    >
      <div style={{ flex: 1, minWidth: 0 }}>
        <SearchField value={value} onClear={() => onChange("")}>
          <SearchField.Group>
            <SearchField.SearchIcon />
            <SearchField.Input
              ref={fieldRef}
              aria-label={fieldLabel}
              placeholder={fieldLabel}
              onChange={(event) => onChange(event.target.value)}
              onKeyDown={(event) => {
                if (
                  event.key === "Enter" &&
                  onEnter &&
                  !isImeKey(event.nativeEvent)
                ) {
                  event.preventDefault();
                  onEnter(event.shiftKey);
                }
              }}
            />
            <SearchField.ClearButton aria-label={t("common.clearSearch")} />
          </SearchField.Group>
        </SearchField>
      </div>
      {status}
      <Tooltip>
        <Button
          aria-label={t("find.close")}
          onClick={onClose}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={X} size="xs" />
        </Button>
        <Tooltip.Content>{t("find.close")}</Tooltip.Content>
      </Tooltip>
    </div>
  );
}
