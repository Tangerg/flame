import { useRef, useState } from "react";
import {
  Diagram,
  Flow,
  FormField,
  FrameCanvas,
  Playback,
  RecordGroup,
  Select,
  type CanvasItem,
  type DiagramShape,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

function route(locale: LabLocale) {
  const copy = foundationMessages[locale];
  return [
    { key: "pier", label: copy.flowDock, detail: copy.flowDockNote, x: 54, y: 90 },
    { key: "bridge", label: copy.flowBridge, detail: copy.flowBridgeNote, x: 176, y: 46 },
    { key: "mill", label: copy.flowMill, detail: copy.flowMillNote, x: 304, y: 122 },
    { key: "lake", label: copy.flowLake, detail: copy.flowLakeNote, x: 426, y: 65 },
  ];
}

function labels(locale: LabLocale) {
  const copy = foundationMessages[locale];
  return {
    play: copy.playThrough,
    pause: copy.pauseHere,
    previous: copy.previousStep,
    next: copy.nextStep,
    restart: copy.backToStart,
  };
}

function Journey({ locale, variant, observe, playing }: LabExampleProps & { playing?: boolean }) {
  const title = foundationMessages[locale].flowRoute;
  const stops = route(locale);
  const [step, setStep] = useState(1);
  function move(next: number) {
    setStep(next);
    observe("step", next);
  }
  return (
    <FormField label={title}>
      <Flow
        items={stops}
        connector={variant === views.stops.id ? "line" : "arrow"}
        value={step}
        disabled={variant === views.disabled.id}
        onValueChange={move}
      />
      {playing && (
        <Playback.Controls
          label={title}
          labels={labels(locale)}
          count={stops.length}
          index={step - 1}
          onIndexChange={(index) => move(index + 1)}
        />
      )}
    </FormField>
  );
}

export function FlowExample(props: LabExampleProps) {
  return <Journey {...props} />;
}

function Measurement({
  locale,
  variant,
  observe,
  playing,
}: LabExampleProps & { playing?: boolean }) {
  const copy = foundationMessages[locale];
  const vertical = variant === views.vertical.id;
  const min = vertical ? -20 : 20;
  const max = vertical ? 20 : 90;
  const [value, setValue] = useState(vertical ? 0 : 32);
  const label = vertical ? copy.levelAxis : copy.lightRadius;
  const meter = new Intl.NumberFormat(locale, { style: "unit", unit: "meter" });
  function move(next: number) {
    const rounded = Math.round(next);
    setValue(rounded);
    observe("value", rounded);
  }
  const level = 110 - 4 * value;
  const shapes: DiagramShape[] = vertical
    ? [
        { kind: "rect", x: 92, y: 30, width: 296, height: 160, tone: "muted" },
        {
          kind: "rect",
          x: 92,
          y: level,
          width: 296,
          height: 190 - level,
          tone: "accent",
          fill: "soft",
          stroke: "none",
        },
        { kind: "line", x: 76, y: 110, x2: 404, y2: 110, tone: "muted", lineStyle: "dashed" },
        { kind: "line", x: 92, y: level, x2: 388, y2: level, tone: "accent", stroke: "strong" },
      ]
    : [
        { kind: "circle", x: 240, y: 110, r: max, tone: "muted", lineStyle: "dashed" },
        { kind: "circle", x: 240, y: 110, r: value, fill: "soft", tone: "accent" },
        { kind: "point", x: 240, y: 110 },
        { kind: "line", x: 240, y: 110, x2: 240 + value, y2: 110 },
      ];
  return (
    <div>
      <Diagram
        label={label + " · " + meter.format(value)}
        width={480}
        height={220}
        shapes={shapes}
        handle={{
          label,
          value,
          min,
          max,
          step: 1,
          onValueChange: move,
          ...(vertical
            ? { axis: "y", start: 190, end: 30, cross: 240 }
            : { axis: "radius", center: 240, start: 240 + min, end: 240 + max, cross: 110 }),
        }}
      />
      {playing && (
        <Playback.Controls
          mode="motion"
          label={label}
          labels={labels(locale)}
          count={max - min + 1}
          index={value - min}
          onIndexChange={(index) => move(min + index)}
        />
      )}
    </div>
  );
}

export function FrameCanvasExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const picker = useRef<HTMLButtonElement>(null);
  const readOnly = variant === views.readOnly.id;
  const [selected, setSelected] = useState<string>("map");
  const [items, setItems] = useState<CanvasItem[]>([
    {
      key: "title",
      label: copy.readerTitle,
      fill: "plain",
      frame: { x: 30, y: 18, width: 280, height: 42 },
    },
    { key: "photo", label: copy.viewPictures, frame: { x: 30, y: 78, width: 286, height: 212 } },
    {
      key: "map",
      label: copy.viewMap,
      fill: "accent",
      frame: { x: 356, y: 50, width: 218, height: 132 },
      rotation: variant === views.rotated.id ? -15 : 0,
    },
    {
      key: "data",
      label: copy.viewReadings,
      fill: "muted",
      frame: { x: 356, y: 220, width: 218, height: 70 },
    },
  ]);
  function select(key: string | null) {
    setSelected(key ?? "all");
    if (key === null) picker.current?.focus();
    observe("selection", key);
  }
  return (
    <RecordGroup>
      <FrameCanvas
        label={copy.frameLayout}
        description={readOnly ? undefined : copy.frameKeys}
        width={620}
        height={320}
        items={items}
        selectedKey={selected === "all" ? undefined : selected}
        onSelectionChange={select}
        onFrameChange={
          readOnly
            ? undefined
            : (key, frame) => {
                setItems(items.map((item) => (item.key === key ? { ...item, frame } : item)));
                observe(
                  "frame",
                  `${key} · ${frame.x}, ${frame.y} · ${frame.width} × ${frame.height}`,
                );
              }
        }
        onDelete={
          readOnly
            ? undefined
            : (key) => {
                setItems(items.filter((item) => item.key !== key));
                select(null);
                observe("delete", key);
              }
        }
      />
      <Select
        ref={picker}
        aria-label={copy.selectionValue}
        options={[
          { value: "all", label: copy.frameLayout },
          ...items.map(({ key, label }) => ({ value: key, label })),
        ]}
        value={selected}
        onValueChange={select}
      />
    </RecordGroup>
  );
}

export function DiagramExample(props: LabExampleProps) {
  const { locale, variant, observe } = props;
  const [selection, setSelection] = useState<string>();
  if (variant !== views.stops.id) return <Measurement {...props} />;
  const stops = route(locale);
  return (
    <Diagram
      label={foundationMessages[locale].flowRoute}
      width={480}
      height={202}
      shapes={[
        { kind: "polyline", points: stops, tone: "muted", lineStyle: "dotted" },
        ...stops.map(({ key, label, x, y }): DiagramShape => ({
          kind: "group",
          key,
          label,
          translateX: x,
          translateY: y,
          shapes: [
            { kind: "rect", x: -21, y: -20, width: 42, height: 84, fill: "none", stroke: "none" },
            { kind: "circle", x: 0, y: 0, r: 20, fill: "soft" },
            { kind: "point", x: 0, y: 0 },
            { kind: "label", x: 0, y: 48, text: label },
          ],
        })),
      ]}
      selectedKey={selection}
      onSelectionChange={(key) => {
        setSelection(key ?? undefined);
        observe("selection", key);
      }}
    />
  );
}

export function PlaybackExample(props: LabExampleProps) {
  return (
    <Playback>
      <RecordGroup>
        {props.variant !== views.sweep.id && <Journey {...props} playing />}
        {props.variant !== views.stepPlay.id && <Measurement {...props} playing />}
      </RecordGroup>
    </Playback>
  );
}
