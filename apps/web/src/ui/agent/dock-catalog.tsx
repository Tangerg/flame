import { useRef, type RefObject } from "react";
import * as stylex from "@stylexjs/stylex";
import { space } from "@flame/ui/tokens.stylex";
import { CatalogList, type CatalogPickerGroup } from "@/ui/atoms/index";
const styles = stylex.create({
  root: {
    display: "flex",
    minHeight: 0,
    height: "100%",
    flexDirection: "column",
    paddingInline: "var(--dock-content-edge)",
    paddingBlock: `var(--dock-content-edge) ${space.s4}`,
  },
  // Search and option fills bleed by the rows' inset; their text keeps the column edge.
  catalog: { display: "flex", flex: 1, minHeight: 0, marginInline: `calc(-1 * ${space.s2})` },
});

export function AgentDockCatalog({
  groups,
  title,
  placeholder,
  emptyLabel,
  clearLabel,
  searchRef,
  onSelect,
}: {
  groups: CatalogPickerGroup[];
  title: string;
  placeholder: string;
  emptyLabel: string;
  clearLabel: string;
  searchRef?: RefObject<HTMLInputElement | null>;
  onSelect: (id: string, origin: HTMLElement) => void;
}) {
  const fallbackSearchRef = useRef<HTMLInputElement>(null);
  const inputRef = searchRef ?? fallbackSearchRef;
  return (
    <div {...stylex.props(styles.root)}>
      <h2 className="sr-only">{title}</h2>
      <div {...stylex.props(styles.catalog)}>
        <CatalogList
          groups={groups}
          label={title}
          placeholder={placeholder}
          emptyLabel={emptyLabel}
          clearLabel={clearLabel}
          inputRef={inputRef}
          onSelect={(item) => {
            if (inputRef.current) onSelect(item.id, inputRef.current);
          }}
        />
      </div>
    </div>
  );
}
