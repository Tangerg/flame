import { FileSearch } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useMemo, useRef, useState } from "react";
import { FileIcon } from "../basic/file-icon";
import { Icon } from "../basic/font-scale";
import { InlineAutocomplete } from "./inline-autocomplete";
import { Popover } from "../basic/popover";
import { ReviewCounts, ReviewPath, type ReviewFile } from "./review";
import { color, layout, radius, space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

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
    () =>
      matchingFiles(files, query).map((file) => ({
        id: file.path,
        label: (
          <>
            <FileIcon
              path={file.path}
              size="md"
              {...stylex.props(styles.icon)}
            />
            <ReviewPath {...file} />
            <ReviewCounts {...file} />
          </>
        ),
      })),
    [files, query],
  );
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
        <Icon glyph={FileSearch} />
      </Tooltip.Button>
      <Popover.Content
        aria-label={labels.open}
        placement="bottom end"
        offset={6}
        initialFocus={input}
        finalFocus={() => !jumped.current}
        {...stylex.props(styles.popup)}
      >
        <InlineAutocomplete
          label={labels.open}
          variant="menu"
          search={{
            ref: input,
            label: labels.find,
            clearLabel: labels.clear,
            value: query,
            onValueChange: setQuery,
          }}
          results={results}
          empty={labels.none}
          onSelect={({ id }) => {
            jumped.current = true;
            setOpen(false);
            onJump(id);
          }}
        />
      </Popover.Content>
    </Popover>
  );
}
