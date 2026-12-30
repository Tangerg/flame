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
import { availableFocusTarget, isConcealed } from "./focus";
import { ContentVisibilityContext } from "./content-visibility";
import { useHiddenRootRetirement } from "./popup-visibility";
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog";
import { Autocomplete } from "@base-ui/react/autocomplete";
import { Search } from "@flame/icons/react";
import { Icon } from "./font-scale";
import { NoticeFocus } from "./notice";
import { MODAL_SCRIM, modalPanel } from "./floating-surface";
import { MENU_SURFACE } from "./control-surface";
import { color, layout, space, type, weight } from "./tokens.stylex";
import { floatingRow } from "./option-row";
import { guardComboboxEnter } from "./combobox-enter";
const styles = stylex.create({
  panel: {
    display: "flex",
    width: "min(520px, calc(100dvw - var(--layout-compact-gutter) * 2))",
    flexDirection: "column",
    overflow: "hidden",
  },
  contents: { display: "contents" },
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
    outline: "none",
    "::placeholder": { color: color.foregroundFaint },
  },
  list: {
    minHeight: 0,
    maxHeight: "calc(var(--spacing) * 80)",
    overflowY: "auto",
    overscrollBehavior: "contain",
  },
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
  groupLabel: {
    color: color.muted,
    fontWeight: weight.medium,
    paddingInline: space.s2,
    // Closer to its own rows than to the group before.
    paddingBlockStart: {
      default: space.s3,
      ":is(:first-child > *)": space.s1_5,
    },
    paddingBlockEnd: space.s1,
  },
});

interface SearchOption {
  key: string;
  onSelect: (origin?: HTMLElement) => void;
  children: ReactNode;
}

interface SearchGroup {
  key: string;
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
  const retirement = useHiddenRootRetirement<
    DialogPrimitive.Root.Actions,
    DialogPrimitive.Root.ChangeEventDetails
  >({ open, onOpenChange });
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
    <DialogPrimitive.Root
      open={open}
      {...retirement}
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
      <DialogPrimitive.Portal>
        <DialogPrimitive.Backdrop
          className={stylex.props(MODAL_SCRIM).className}
        />
        <DialogPrimitive.Popup
          ref={popupRef}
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
          {...stylex.props(modalPanel("top"), styles.panel)}
        >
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
        </DialogPrimitive.Popup>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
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
      key={option.key}
      value={option}
      index={index}
      {...stylex.props(floatingRow("flex", "lg"))}
      onClick={() => onChoose(option)}
    >
      {option.children}
    </Autocomplete.Item>
  );

  return (
    <Autocomplete.Root<SearchOption | SearchGroup>
      inline={feedback == null}
      open={open && feedback == null}
      mode="none"
      items={items}
      autoHighlight="always"
      loopFocus
      value={query}
      onValueChange={controlledQuery?.onChange ?? setInput}
      itemToStringValue={(option) => option.key}
    >
      <div {...stylex.props(styles.contents)}>
        <div {...stylex.props(styles.queryRow)}>
          <Icon glyph={Search} size="md" />
          <Autocomplete.Input
            ref={queryRef}
            data-chrome-focus=""
            autoFocus={open}
            onKeyDown={(event) =>
              guardComboboxEnter(
                event,
                open && items.length > 0 ? viewportRef.current : null,
              )
            }
            placeholder={placeholder}
            aria-label={placeholder}
            aria-describedby={descriptionId}
            {...stylex.props(styles.input)}
          />
        </div>
        <div
          ref={viewportRef}
          {...stylex.props(MENU_SURFACE.content, styles.list)}
        >
          <div {...stylex.props(styles.notices)}>{notice}</div>
          <Autocomplete.List aria-label={label} hidden={feedback != null}>
            {(item: SearchGroup | SearchOption, index: number) =>
              "items" in item ? (
                <Autocomplete.Group key={item.key} items={item.items}>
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
        </div>
        {footer && <div {...stylex.props(styles.footer)}>{footer}</div>}
      </div>
    </Autocomplete.Root>
  );
}
