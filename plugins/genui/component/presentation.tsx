import { Component, type ReactNode } from "react";
import * as token from "@flame/ui/tokens.stylex";
import {
  Metadata,
  Skeleton,
  SkeletonGroup,
  SkeletonList,
  SkeletonText,
} from "@flame/ui";
import type { Pending } from "../contracts/catalog";
import { InvalidReading, useDisplay } from "./display";

type Reading = { value: unknown; children: ReactNode; fallback: string };

// A missing or wrong-typed reading can become valid on the next edit.
// Keep other components mounted. Unexpected failures still reach the host.
export class ReadingBoundary extends Component<
  Reading,
  { value: unknown; failed: boolean }
> {
  override state = { value: this.props.value, failed: false };
  static getDerivedStateFromProps(props: Reading, state: { value: unknown }) {
    return props.value === state.value
      ? null
      : { value: props.value, failed: false };
  }
  static getDerivedStateFromError(error: unknown) {
    if (!(error instanceof InvalidReading)) throw error;
    return { failed: true };
  }
  override render() {
    return this.state.failed ? (
      <Metadata>{this.props.fallback}</Metadata>
    ) : (
      this.props.children
    );
  }
}

// Match a one-line FormField at the current density and text scale.
export const pendingFieldHeight = `calc(${token.fontSize.uiSm} * ${token.leading.body} + ${token.layout.labelGap} + max(var(--control-target-min, 0px), var(--control-height-md)))`;

const heights = {
  line: "1.5em",
  section: "2.25rem",
  field: pendingFieldHeight,
  metric: "3em",
  plot: "14em",
  sparkline: "3.5em",
};

export function PendingView({
  kind,
  values,
}: {
  kind: Pending;
  values: Record<string, unknown>;
}) {
  const { t } = useDisplay();
  const { label, width, height, weight } = values;
  const description = t("block.preview");
  if (kind === "table")
    return <SkeletonList label={description} variant="label" />;
  if (kind === "diff") return <SkeletonText label={description} />;
  const diagram = kind === "diagram";
  const preferred =
    kind === "field"
      ? "16rem"
      : kind === "metric"
        ? "12em"
        : kind === "line"
          ? "10em"
          : "100%";
  return (
    <SkeletonGroup
      label={description}
      style={{
        minWidth: 0,
        maxWidth: "100%",
        width: preferred,
        flexGrow: typeof weight === "number" ? weight : undefined,
      }}
    >
      {(diagram || kind === "plot") && typeof label === "string" && (
        <Metadata>{label}</Metadata>
      )}
      <Skeleton
        style={
          diagram
            ? {
                width: "100%",
                maxHeight: "24rem",
                aspectRatio:
                  typeof width === "number" && typeof height === "number"
                    ? width + " / " + height
                    : "2 / 1",
              }
            : { height: heights[kind], width: kind === "line" ? "65%" : "100%" }
        }
      />
    </SkeletonGroup>
  );
}
