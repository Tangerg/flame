import { Columns } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useCallback, useState } from "react";
import { Icon, useFontSize } from "../basic/font-scale";
import { ToggleButton } from "../basic/toggle-button";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  narrow: { display: { default: null, ":not(:focus)": "none" } },
});

export function useDiffWidth() {
  const [canSplit, setCanSplit] = useState(false);
  const font = useFontSize();
  const measure = useCallback(
    (node: HTMLDivElement | null) => {
      if (!node) return;
      const resize = () => {
        const width = node.clientWidth;
        if (width) setCanSplit(width >= 2 * Math.max(176, 13 * font));
      };
      resize();
      const observer = new ResizeObserver(resize);
      observer.observe(node);
      return () => observer.disconnect();
    },
    [font],
  );

  return { measure, canSplit };
}

export function DiffLayoutButton({
  label,
  canSplit,
  split,
  onChange,
}: {
  label: string;
  canSplit: boolean;
  split: boolean;
  onChange: (split: boolean) => void;
}) {
  return (
    <Tooltip>
      <ToggleButton
        aria-label={label}
        variant="ghost"
        size="sm"
        isIconOnly
        aria-disabled={!canSplit || undefined}
        pressed={split}
        onPressedChange={canSplit ? onChange : undefined}
        {...stylex.props(!canSplit && styles.narrow)}
      >
        <Icon glyph={Columns} size="md" />
      </ToggleButton>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
  );
}
