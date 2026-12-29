import * as token from "@flame/ui/tokens.stylex";
import type { CSSProperties, RefObject } from "react";
import { X } from "@flame/icons/react";
import {
  isFindKey,
  isImeKey,
  SearchField,
  Button,
  Tooltip,
  Icon,
} from "@flame/ui";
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

export function containsQuery(text: string, query: string) {
  return text.toLocaleLowerCase().includes(query.toLocaleLowerCase());
}

/**
 * Repeating Find on the already-focused field fires no focus-in, so every
 * explicit entry also asks the containing scroller to reveal the field.
 */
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
  onChange,
  onClose,
}: {
  t: Translate;
  label: string;
  fieldLabel: string;
  value: string;
  fieldRef: RefObject<HTMLInputElement | null>;
  onChange: (value: string) => void;
  onClose: () => void;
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
        ) {
          return;
        }
        event.preventDefault();
        onClose();
      }}
      onKeyDown={(event) => {
        if (event.defaultPrevented || !isFindKey(event.nativeEvent)) return;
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
      <SearchField
        ref={fieldRef}
        aria-label={fieldLabel}
        clearLabel={t("common.clearSearch")}
        value={value}
        onValueChange={onChange}
        style={{ flex: 1, minWidth: 0 }}
      />
      <Tooltip>
        <Button
          aria-label={t("find.close")}
          onClick={onClose}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={X} />
        </Button>
        <Tooltip.Content>{t("find.close")}</Tooltip.Content>
      </Tooltip>
    </div>
  );
}
