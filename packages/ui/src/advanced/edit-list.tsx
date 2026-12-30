import * as stylex from "@stylexjs/stylex";
import { ChoiceList, type ChoiceListProps } from "./choice-list";
import { useMoreRows } from "./more-rows";
import { RecordButton, RecordGroup, RecordSummary } from "../basic/records";
import { InlineDiff } from "../basic/inline-diff";
import { layout, rowInset, space } from "../tokens.stylex";
import { vocab } from "../vocabulary";

export interface EditLine {
  label?: string;
  original: string;
  revised: string;
}

export interface EditItem<Target = never> {
  key: string;
  title: string;
  status?: string;
  lines: readonly EditLine[];
  target?: Target;
}

export type EditListProps<Target = never> = {
  label: string;
  locale?: string;
  items: readonly EditItem<Target>[];
  describe(original: string, revised: string): string;
} & (
  | {
      onOpen?(target: Target, origin: HTMLButtonElement): void;
      page?: { size: number; label(count: number): string };
      selection?: never;
    }
  | {
      selection: Pick<ChoiceListProps, "value" | "pending" | "onValueChange">;
      onOpen?: never;
      page?: never;
    }
);

const styles = stylex.create({
  row: { paddingInline: rowInset.inline, paddingBlock: layout.rowPadding },
  line: { display: "flex", alignItems: "baseline", gap: space.s1_5 },
});

export function EditList<Target>({
  items,
  label,
  describe,
  locale,
  page,
  onOpen,
  selection,
}: EditListProps<Target>) {
  const { rows, refFor, more } = useMoreRows(
    items,
    page && {
      initial: page.size,
      step: page.size,
      label: page.label,
    },
  );
  if (!items.length) return null;
  const entries = rows.map((item) => {
    const { title, status, lines } = item;
    const description = lines
      .map(({ label, original, revised }) =>
        [label, original !== revised ? describe(original, revised) : original]
          .filter(Boolean)
          .join(" "),
      )
      .join("\n");
    const content = (
      <RecordSummary
        title={title}
        status={status && <span {...stylex.props(vocab.muted)}>{status}</span>}
        description={
          lines.length > 0 &&
          lines.map(({ label, original, revised }, index) => (
            <span key={index} {...stylex.props(styles.line)}>
              {label && <span {...stylex.props(vocab.muted)}>{label}</span>}
              <InlineDiff
                original={original}
                revised={revised}
                locale={locale}
              />
            </span>
          ))
        }
      />
    );
    return {
      item,
      option: {
        value: item.key,
        label: [title, status].filter(Boolean).join(" · "),
        description: description || undefined,
        content,
      },
    };
  });
  if (selection) {
    return (
      <ChoiceList
        multiple
        aria-label={label}
        options={entries.map((entry) => entry.option)}
        {...selection}
      />
    );
  }
  return (
    <>
      <RecordGroup variant="list" aria-label={label}>
        {entries.map(({ item, option }) => {
          const { target, key } = item;
          const ref = refFor(item);
          if (target !== undefined && onOpen) {
            return (
              <RecordButton
                key={key}
                ref={ref}
                aria-label={option.label}
                aria-description={option.description}
                onClick={({ currentTarget }) => onOpen(target, currentTarget)}
              >
                {option.content}
              </RecordButton>
            );
          }
          return (
            <div
              key={key}
              ref={ref}
              tabIndex={ref ? -1 : undefined}
              {...stylex.props(styles.row)}
            >
              <span className="sr-only">
                {option.label} {option.description}
              </span>
              <span aria-hidden="true">{option.content}</span>
            </div>
          );
        })}
      </RecordGroup>
      {more}
    </>
  );
}
