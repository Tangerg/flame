import { Diagram, Metadata, type DiagramShape } from "@flame/ui";
import { text, useDisplay, type Renderers } from "./display";

type Shape = Parameters<Renderers["diagram"]>[0]["props"]["shapes"][number];

// Binding results may be absent or outside the range of SVG's float coordinates.
function coordinate(value: unknown) {
  return typeof value === "number" && Number.isFinite(Math.fround(value));
}

function point({ x, y }: { x?: unknown; y?: unknown }) {
  return coordinate(x) && coordinate(y);
}

function resolved(shape: Shape): shape is Shape & DiagramShape {
  if (shape.key && (typeof shape.label !== "string" || !shape.label.trim()))
    return false;
  if (shape.kind === "polyline") return shape.points.every(point);
  if (!point(shape)) return false;
  switch (shape.kind) {
    case "point":
      return true;
    case "line":
    case "arrow":
      return coordinate(shape.x2) && coordinate(shape.y2);
    case "rect":
      return (
        coordinate(shape.width) &&
        coordinate(shape.height) &&
        shape.width >= 0 &&
        shape.height >= 0
      );
    case "circle":
      return coordinate(shape.r) && shape.r >= 0;
    case "arc":
      return (
        coordinate(shape.r) &&
        shape.r >= 0 &&
        coordinate(shape.start) &&
        coordinate(shape.end) &&
        Math.abs(shape.end - shape.start) <= 360
      );
    case "label":
      return typeof shape.text === "string";
  }
}

export const diagram: Renderers["diagram"] = ({ props }) => {
  const { t } = useDisplay();
  const { width, height, shapes, selection } = props;
  if (
    !coordinate(width) ||
    !coordinate(height) ||
    !Math.fround(width) ||
    !Math.fround(height) ||
    !shapes.every(resolved)
  )
    return (
      <Metadata>
        {text(props.label)} · {t("diagram.unavailable")}
      </Metadata>
    );
  return (
    <Diagram
      label={text(props.label)}
      width={width}
      height={height}
      shapes={shapes}
      selectedKey={selection?.value}
      onSelectionChange={selection && ((key) => selection.setValue(key ?? ""))}
    />
  );
};
