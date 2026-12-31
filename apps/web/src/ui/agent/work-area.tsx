import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithoutRef } from "react";
import { plane } from "./planes";

const styles = stylex.create({
  area: {
    position: "relative",
    display: "flex",
    flex: 1,
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
    overflow: "clip",
  },
});

/** What the window is open for, on the plane of its headers. */
export function AgentWorkArea({
  label,
  ...props
}: Omit<ComponentPropsWithoutRef<"main">, "className" | "style"> & { label: string }) {
  return <main aria-label={label} {...props} {...stylex.props(plane.head, styles.area)} />;
}
