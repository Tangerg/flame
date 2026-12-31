import * as stylex from "@stylexjs/stylex";
import {
  type ReactElement,
  type ReactNode,
  type RefObject,
  use,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { availableFocusTarget, isConcealed } from "../focus";
import { ContentVisibilityContext } from "../content-visibility";
import { Search } from "@flame/icons/react";
import { Icon } from "../basic/font-scale";
import { Autocomplete } from "../basic/autocomplete";
import { Modal } from "../basic/modal";
import { optionItem } from "../basic/option-item.styles";
import { ScrollShadow } from "../basic/scroll-shadow";
import { controlStyles } from "../control.styles";
import { NoticeFocus } from "../notice-focus";
import {
  color,
  fontSize,
  layout,
  radius,
  space,
  type,
  weight,
} from "../tokens.stylex";

const styles = stylex.create({
  place: { paddingBlockStart: space.s24 },
  panel: { padding: 0, borderRadius: radius.floatingPanel },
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
  // Apart from the fill of the first result.
  notices: {
    display: "grid",
    gap: space.s1,
    paddingBlockEnd: {
      default: 0,
      ":has(> [data-slot='notice'])": space.s1,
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
  descriptionId?: string;
  empty: ReactNode;
  feedback?: ReactElement | null;
  notice?: ReactNode;
  footer?: ReactNode;
}

interface Opening {
  readonly completion: symbol;
  readonly origin: HTMLElement | null;
  readonly restore: (() => void) | null;
}

interface Delivery {
  readonly completion: symbol;
  deliver: (() => void) | undefined;
}

function captureOpening(
  captureFocusReturn: SearchOverlayProps["captureFocusReturn"],
): Opening {
  const active = document.activeElement;
  const origin = active instanceof HTMLElement ? active : null;
  return {
    completion: Symbol(),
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
  descriptionId,
  empty,
  feedback,
  notice,
  footer,
}: SearchOverlayProps) {
  const owner = use(ContentVisibilityContext);
  const [wasOpen, setWasOpen] = useState(open);
  const [opening, setOpening] = useState(() =>
    open ? captureOpening(captureFocusReturn) : null,
  );
  const pending = useRef<Delivery | null>(null);
  const popupRef = useRef<HTMLDivElement>(null);
  const ownQuery = useRef<HTMLInputElement>(null);
  const queryRef = query?.ref ?? ownQuery;
  const returnToQuery = useMemo(
    () => ({ previous: queryRef, body: popupRef }),
    [queryRef],
  );
  const [completion, setCompletion] = useState<symbol | null>(null);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) setOpening(captureOpening(captureFocusReturn));
  }

  useLayoutEffect(() => {
    if (open) pending.current = null;
  }, [open]);

  useEffect(() => {
    const delivery = pending.current;
    if (
      !delivery?.deliver ||
      open ||
      delivery.completion !== completion ||
      completion !== opening?.completion
    ) {
      return;
    }
    const deliver = delivery.deliver;
    // Keep the intent until reopening: Base UI may still settle its return focus.
    delivery.deliver = undefined;
    deliver();
  }, [completion, open, opening]);

  return (
    <Modal
      open={open}
      onOpenChange={onOpenChange}
      onOpenChangeComplete={(nextOpen) => {
        if (nextOpen || open || !opening) return;
        const { origin, restore } = opening;
        if (!pending.current && origin && restore) {
          const popup = popupRef.current;
          pending.current = {
            completion: opening.completion,
            deliver: () => {
              const doc = origin.ownerDocument;
              const active = doc.activeElement;
              if (
                (active === doc.body ||
                  active === origin ||
                  popup?.contains(active)) &&
                origin.isConnected &&
                !isConcealed(origin)
              ) {
                restore();
              }
            },
          };
        }
        // The next committed effect runs after the modal's isolation cleanup.
        if (pending.current?.completion === opening.completion) {
          setCompletion(opening.completion);
        }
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
            if (pending.current || opening?.restore) return false;
            const opener = opening?.origin;
            const active = document.activeElement;
            if (
              active !== document.body &&
              active !== opener &&
              !popupRef.current?.contains(active)
            ) {
              return false;
            }
            return availableFocusTarget(opener)
              ? opener
              : (owner.fallbackFocus?.current ?? null);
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
                descriptionId={descriptionId}
                empty={empty}
                feedback={feedback}
                notice={notice}
                footer={footer}
                queryRef={queryRef}
                onChoose={(option) => {
                  if (!open || !opening || pending.current) return;
                  const run = option.onSelect;
                  const { origin: opener, restore } = opening;
                  const popup = popupRef.current;
                  pending.current = {
                    completion: opening.completion,
                    deliver: () => {
                      const doc = popup?.ownerDocument ?? document;
                      const active = doc.activeElement;
                      if (
                        (active === doc.body || popup?.contains(active)) &&
                        opener?.isConnected &&
                        !isConcealed(opener)
                      ) {
                        if (restore) {
                          restore();
                        } else {
                          opener.focus({ preventScroll: true });
                        }
                      }
                      run(opener ?? undefined);
                    },
                  };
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
  descriptionId,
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
      className={(state) =>
        stylex.props(optionItem(state), styles.option).className
      }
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
          aria-describedby={descriptionId}
          {...stylex.props(styles.input, controlStyles.ringless)}
        />
      </div>
      <ScrollShadow ref={viewportRef} size={24} {...stylex.props(styles.list)}>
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
