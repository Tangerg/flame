import * as stylex from "@stylexjs/stylex";
import {
  type ReactElement,
  type ReactNode,
  type RefObject,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { availableFocusTarget, isConcealed } from "../focus";
import { useFallbackFocus } from "../content-visibility";
import { Search } from "@flame/icons/react";
import { Icon } from "../basic/font-scale";
import { Autocomplete } from "../basic/autocomplete";
import { Modal } from "../basic/modal";
import { noticeMark } from "../basic/notice.stylex";
import { optionItem } from "../basic/option-item.styles";
import { ScrollShadow } from "../basic/scroll-shadow";
import { controlStyles } from "../control.styles";
import { NoticeFocus } from "../notice-focus";
import { color, fontSize, layout, space, type, weight } from "../tokens.stylex";
import { ownsPopupFocus } from "./choice-focus";

const styles = stylex.create({
  place: { paddingBlockStart: space.s24 },
  panel: { padding: 0 },
  queryRow: {
    display: "flex",
    alignItems: "center",
    gap: space.s2_5,
    paddingInline: `calc(${layout.menuInset} + ${space.s2})`,
    paddingBlock: space.s2_5,
    color: color.muted,
    flexShrink: 0,
  },
  input: {
    flex: 1,
    minWidth: 0,
    appearance: "none",
    borderWidth: 0,
    padding: 0,
    backgroundColor: "transparent",
    color: color.foreground,
    font: "inherit",
    "::placeholder": { color: color.foregroundFaint },
  },
  list: {
    minHeight: 0,
    maxHeight: "calc(var(--spacing) * 80)",
    padding: layout.menuInset,
    overscrollBehavior: "contain",
  },
  option: { minHeight: "var(--control-height-lg)", fontSize: fontSize.uiMd },
  footer: {
    display: "flex",
    flexShrink: 0,
    justifyContent: "flex-end",
    padding: layout.menuInset,
  },
  remarks: {
    display: "grid",
    gap: space.s0_5,
    paddingInline: space.s2,
    // The live region stays to be heard, and takes room only when it speaks.
    paddingBlockEnd: { default: 0, ":has(> :not(:empty))": space.s2 },
    color: color.muted,
  },
  // Apart from the fill of the first result.
  notices: {
    display: "grid",
    gap: space.s1,
    paddingBlockEnd: {
      default: 0,
      [`:has(> ${noticeMark.box})`]: space.s1,
    },
  },
  // Its name is closer to its own rows than to the group before.
  group: { ":not(:first-child)": { marginBlockStart: space.s1_5 } },
  groupLabel: {
    color: color.muted,
    fontWeight: weight.medium,
    paddingInline: space.s2,
    paddingBlockStart: space.s1_5,
    paddingBlockEnd: space.s1,
  },
});

interface SearchOption {
  id: string;
  onSelect: (origin?: HTMLElement) => void;
  children: ReactNode;
}

interface SearchGroup {
  id: string;
  label: string;
  items: readonly SearchOption[];
}

interface SearchOverlayProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  captureFocusReturn?: (origin: HTMLElement) => (() => void) | null;
  label: string;
  placeholder: string;
  options: (
    query: string,
  ) => readonly SearchOption[] | { groups: readonly SearchGroup[] };
  query?: {
    value: string;
    onChange: (value: string) => void;
    ref?: RefObject<HTMLInputElement | null>;
  };
  /** What to know about the search itself. It also describes the query. */
  description?: string;
  /** How far the search has come or what it missed, which is announced. */
  status?: string;
  empty: ReactNode;
  feedback?: ReactElement | null;
  notice?: ReactNode;
  footer?: ReactNode;
}

interface Opening {
  readonly origin: HTMLElement | null;
  readonly restore: (() => void) | null;
}

/** The chosen option, which leaves the focus to what it runs. */
type Handoff = { run?: SearchOption["onSelect"] };

function captureOpening(
  captureFocusReturn: SearchOverlayProps["captureFocusReturn"],
): Opening {
  const active = document.activeElement;
  const origin = active instanceof HTMLElement ? active : null;
  return {
    origin,
    restore: origin ? (captureFocusReturn?.(origin) ?? null) : null,
  };
}

export function SearchOverlay({
  open,
  onOpenChange,
  captureFocusReturn,
  label,
  placeholder,
  options,
  query,
  description,
  status,
  empty,
  feedback,
  notice,
  footer,
}: SearchOverlayProps) {
  const fallbackFocus = useFallbackFocus();
  const [wasOpen, setWasOpen] = useState(open);
  const [opening, setOpening] = useState(() =>
    open ? captureOpening(captureFocusReturn) : null,
  );
  const handoff = useRef<Handoff | null>(null);
  const popupRef = useRef<HTMLDivElement>(null);
  const ownQuery = useRef<HTMLInputElement>(null);
  const queryRef = query?.ref ?? ownQuery;
  const returnToQuery = { previous: queryRef, body: popupRef };
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) setOpening(captureOpening(captureFocusReturn));
  }

  useLayoutEffect(() => {
    if (open) handoff.current = null;
  }, [open]);

  function leave({ origin, restore }: Opening) {
    const run = handoff.current?.run;
    if (
      (run || restore) &&
      ownsPopupFocus(origin, popupRef.current) &&
      !isConcealed(origin)
    ) {
      if (restore) {
        restore();
      } else {
        origin.focus({ preventScroll: true });
      }
    }
    if (!run) return;
    // The dialog can still ask where the focus goes after this.
    handoff.current = {};
    run(origin ?? undefined);
  }

  return (
    <Modal
      open={open}
      onOpenChange={onOpenChange}
      onOpenChangeComplete={(isOpen) => {
        if (!isOpen && !open && opening) leave(opening);
      }}
    >
      <Modal.Backdrop>
        <Modal.Container
          ref={popupRef}
          size="lg"
          placement="top"
          aria-label={label}
          // Keys belong to the query, also after a press beside the results.
          onFocus={(event) => {
            if (event.target === event.currentTarget) {
              queryRef.current?.focus({ preventScroll: true });
            }
          }}
          finalFocus={() => {
            if (handoff.current) return false;
            const opener = opening?.origin;
            return availableFocusTarget(opener) ? opener : fallbackFocus();
          }}
          {...stylex.props(styles.place)}
        >
          <Modal.Dialog {...stylex.props(styles.panel)}>
            <NoticeFocus value={returnToQuery}>
              <SearchOverlayContent
                key={open ? "open" : "closed"}
                open={open}
                label={label}
                placeholder={placeholder}
                options={options}
                query={query}
                description={description}
                status={status}
                empty={empty}
                feedback={feedback}
                notice={notice}
                footer={footer}
                queryRef={queryRef}
                onChoose={(option) => {
                  if (!open || handoff.current) return;
                  handoff.current = { run: option.onSelect };
                  onOpenChange(false);
                }}
              />
            </NoticeFocus>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}

type SearchOverlayContentProps = Omit<
  SearchOverlayProps,
  "onOpenChange" | "captureFocusReturn"
> & {
  queryRef: RefObject<HTMLInputElement | null>;
  onChoose: (option: SearchOption) => void;
};

function SearchOverlayContent({
  open,
  label,
  placeholder,
  options,
  query: controlledQuery,
  description,
  status,
  empty,
  feedback,
  notice,
  footer,
  queryRef,
  onChoose,
}: SearchOverlayContentProps) {
  const [input, setInput] = useState("");
  const query = controlledQuery?.value ?? input;
  const viewportRef = useRef<HTMLDivElement>(null);
  const descriptionId = useId();
  const results = feedback == null ? options(query) : [];
  const items =
    "groups" in results
      ? results.groups.filter((group) => group.items.length > 0)
      : results;
  const renderOption = (option: SearchOption, index?: number) => (
    <Autocomplete.Item
      key={option.id}
      value={option}
      index={index}
      look={(state) => stylex.props(optionItem(state), styles.option).className}
      onClick={() => onChoose(option)}
    >
      {option.children}
    </Autocomplete.Item>
  );

  return (
    <Autocomplete<SearchOption | SearchGroup>
      items={items}
      open={open && feedback == null}
      value={query}
      onValueChange={controlledQuery?.onChange ?? setInput}
    >
      <div {...stylex.props(styles.queryRow)}>
        <Icon glyph={Search} size="md" />
        <Autocomplete.Input
          ref={queryRef}
          autoFocus={open}
          viewport={viewportRef}
          placeholder={placeholder}
          aria-label={placeholder}
          aria-describedby={description ? descriptionId : undefined}
          {...stylex.props(styles.input, controlStyles.ringless)}
        />
      </div>
      <ScrollShadow ref={viewportRef} size={24} {...stylex.props(styles.list)}>
        <div {...stylex.props(styles.remarks, type.uiXs)}>
          {description && <div id={descriptionId}>{description}</div>}
          <div role="status">{status}</div>
        </div>
        <div {...stylex.props(styles.notices)}>{notice}</div>
        <Autocomplete.List aria-label={label} hidden={feedback != null}>
          {(item: SearchGroup | SearchOption, index: number) =>
            "items" in item ? (
              <Autocomplete.Group
                key={item.id}
                items={item.items}
                {...stylex.props(styles.group)}
              >
                <Autocomplete.GroupLabel
                  {...stylex.props(styles.groupLabel, type.uiXs)}
                >
                  {item.label}
                </Autocomplete.GroupLabel>
                <Autocomplete.Collection>
                  {(option: SearchOption) => renderOption(option)}
                </Autocomplete.Collection>
              </Autocomplete.Group>
            ) : (
              renderOption(item, index)
            )
          }
        </Autocomplete.List>
        {feedback == null && items.length === 0 && empty}
        {feedback}
      </ScrollShadow>
      {footer && <div {...stylex.props(styles.footer)}>{footer}</div>}
    </Autocomplete>
  );
}
