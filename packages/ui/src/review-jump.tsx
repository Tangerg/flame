import { FileSearch } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useMemo, useRef, useState } from "react";
import { FileIcon } from "./file-icon";
import { Icon } from "./font-scale";
import { InlineAutocomplete } from "./inline-autocomplete";
import { floatingRow } from "./option-row";
import { Popover } from "./popover";
import { ReviewCounts, ReviewPath, type ReviewFile } from "./review";
import { color, layout, radius, space, surface, type } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const styles = stylex.create({
  popup: {
    "--layout-menu-inset": space.s1_5,
    "--menu-item-radius": `max(0px, calc(${radius.floatingPanel} - ${layout.menuInset}))`,
    display: "flex",
    flexDirection: "column",
    width: "min(420px, var(--available-width))",
    maxHeight: "min(400px, var(--available-height))",
    overflow: "hidden",
    borderRadius: radius.floatingPanel,
  },
  header: { flexShrink: 0, padding: layout.menuInset },
  field: { borderRadius: radius.menu },
  list: {
    flex: 1,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
    padding: layout.menuInset,
    paddingBlockStart: 0,
    scrollPaddingBlock: layout.menuInset,
  },
  empty: {
    margin: 0,
    paddingInline: space.s2,
    paddingBlock: space.s4,
    color: color.muted,
    textAlign: "center",
  },
  row: {
    gap: space.s2,
    backgroundColor: {
      default: "transparent",
      ":is([data-highlighted])": surface.default,
    },
  },
  icon: { flexShrink: 0, color: color.muted },
});

const fileName = (path: string) => path.slice(path.lastIndexOf("/") + 1);

// Every word has to appear in the path. Files named like the query come first.
function matchingFiles(files: readonly ReviewFile[], query: string) {
  const words = query.toLocaleLowerCase().split(/\s+/).filter(Boolean);
  const matching = files.filter(({ path, previous }) => {
    const text = `${path} ${previous?.path ?? ""}`.toLocaleLowerCase();
    return words.every((word) => text.includes(word));
  });
  const named = ({ path }: ReviewFile) => {
    const name = fileName(path).toLocaleLowerCase();
    return words.every((word) => name.includes(word));
  };
  return words.length === 0
    ? matching
    : [...matching.filter(named), ...matching.filter((file) => !named(file))];
}

/** Finds a file of a review and takes the reader to it. */
export function ReviewJump({
  files,
  labels,
  onJump,
}: {
  files: readonly ReviewFile[];
  labels: { open: string; find: string; clear: string; none: string };
  /** The caller moves both the reading place and the focus. */
  onJump(path: string): void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const jumped = useRef(false);
  const results = useMemo(
    () => matchingFiles(files, query).map((file) => ({ id: file.path, file })),
    [files, query],
  );
  const slot = (...style: stylex.StyleXStyles[]) =>
    stylex.props(...style).className;
  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        if (next) jumped.current = false;
        setOpen(next);
      }}
      onOpenChangeComplete={(visible) => {
        if (!visible) setQuery("");
      }}
    >
      <Tooltip.Button
        aria-label={labels.open}
        variant="ghost"
        size="sm"
        isIconOnly
      >
        <Icon glyph={FileSearch} size="md" />
      </Tooltip.Button>
      <Popover.Content
        aria-label={labels.open}
        placement="bottom end"
        offset={6}
        initialFocus={input}
        finalFocus={() => !jumped.current}
        className={slot(styles.popup)}
      >
        <InlineAutocomplete
          inputRef={input}
          label={labels.open}
          placeholder={labels.find}
          clearLabel={labels.clear}
          value={query}
          onValueChange={setQuery}
          results={results}
          classNames={{
            header: slot(styles.header),
            field: slot(styles.field),
            list: slot(styles.list),
          }}
          emptyContent={
            <p role="status" {...stylex.props(styles.empty, type.uiSm)}>
              {labels.none}
            </p>
          }
          renderItem={({ file }) => (
            <div
              onClick={() => {
                jumped.current = true;
                setOpen(false);
                onJump(file.path);
              }}
              {...stylex.props(floatingRow("flex", "md"), styles.row)}
            >
              <FileIcon
                path={file.path}
                size="md"
                {...stylex.props(styles.icon)}
              />
              <ReviewPath {...file} />
              <ReviewCounts {...file} />
            </div>
          )}
        />
      </Popover.Content>
    </Popover>
  );
}
