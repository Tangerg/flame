import { useMemo, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  CodeBody,
  CodeMenu,
  ReviewBody,
  ReviewControls,
  ReviewJump,
  Toolbar,
  type ReviewFile,
  type ReviewReader,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

const styles = stylex.create({
  reader: { display: "flex", flexDirection: "column", height: "min(22rem, 85dvh)", minWidth: 0 },
});

const source = [
  "type Trip = { distance: number; minutes: number };",
  "",
  "export function speed(trip: Trip) {",
  "  if (trip.minutes <= 0) return 0;",
  "  return trip.distance * 60 / trip.minutes;",
  "}",
  "",
  "export function fastest(trips: Trip[]) {",
  "  return trips.reduce((best, trip) => speed(trip) > speed(best) ? trip : best);",
  "}",
  "",
  "export function total(trips: Trip[]) {",
  "  return trips.reduce((distance, trip) => distance + trip.distance, 0);",
  "}",
];

export function CodeMenuExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const reader = useRef<HTMLDivElement>(null);
  const [first, setFirst] = useState(1);
  const numbered = variant === views.line.id;
  const lines = source.slice(first - 1, first - 1 + (numbered ? 9 : 6));
  const range = { start: first, end: first + lines.length - 1 };
  return (
    <>
      <Toolbar
        label="trips.ts"
        actions={
          <CodeMenu
            label={copy.more}
            wrapLabel={copy.wrapLines}
            line={
              numbered
                ? {
                    label: copy.goToLine,
                    ...range,
                    onGo(line) {
                      setFirst(Math.min(source.length, line));
                      observe("goToLine", line);
                    },
                    onReturnFocus() {
                      reader.current?.focus();
                    },
                  }
                : undefined
            }
          />
        }
      >
        trips.ts
      </Toolbar>
      <CodeBody
        ref={reader}
        label={copy.exampleCode}
        language="ts"
        lineRange={numbered ? range : undefined}
      >
        {lines.join("\n")}
      </CodeBody>
    </>
  );
}

function change(path: string, before: string, after: string): ReviewFile {
  return {
    path,
    added: 1,
    removed: 1,
    patch: [
      `diff --git a/${path} b/${path}`,
      `--- a/${path}`,
      `+++ b/${path}`,
      "@@ -1 +1 @@",
      "-" + before,
      "+" + after,
      "",
    ].join("\n"),
  };
}

const changes = [
  change(
    "src/trips/speed.ts",
    "export const minutesPerHour = 30;",
    "export const minutesPerHour = 60;",
  ),
  change(
    "tests/trips/speed.ts",
    "expect(speed({ minutes: 30, distance: 15 })).toBe(15);",
    "expect(speed({ minutes: 30, distance: 15 })).toBe(30);",
  ),
  change(
    "src/trips/summary.ts",
    "return trips.map(speed);",
    "return trips.filter(trip => trip.minutes > 0).map(speed);",
  ),
];

function jumpLabels(locale: LabLocale) {
  const copy = foundationMessages[locale];
  return {
    open: copy.goToFile,
    find: copy.findFile,
    clear: copy.clear,
    none: copy.noMatchingFiles,
  };
}

export function ReviewControlsExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const reader = useRef<ReviewReader>(null);
  const [split, setSplit] = useState(variant === views.split.id);
  const [folds, setFolds] = useState<ReadonlyMap<string, boolean>>(new Map());
  const files = useMemo(
    () =>
      (variant === views.oneFile.id ? changes.slice(0, 1) : changes).map((file) => ({
        ...file,
        collapsed: folds.get(file.path),
      })),
    [variant, folds],
  );
  return (
    <div {...stylex.props(styles.reader)}>
      <Toolbar
        label={copy.changedFiles}
        actions={
          <ReviewControls
            files={files}
            labels={{
              jump: jumpLabels(locale),
              split: copy.sideBySide,
              more: copy.more,
              find: copy.findText,
              wrap: copy.wrapLines,
              fold: copy.foldAll,
              unfold: copy.unfoldAll,
            }}
            split={split}
            onSplitChange={(next) => {
              setSplit(next);
              observe("splitChange", next);
            }}
            onJump={(path) => {
              reader.current?.focus();
              reader.current?.reveal(path);
              observe("jump", path);
            }}
            onFind={() => {
              reader.current?.find?.();
              observe("find");
            }}
            onFoldsChange={(next) => {
              setFolds(next);
              observe("collapsed", Array.from(next.values()).filter(Boolean).length);
            }}
          />
        }
      >
        {copy.changedFiles}
      </Toolbar>
      <ReviewBody
        ref={reader}
        label={copy.changedFiles}
        files={files}
        layout={split ? "split" : "unified"}
        onCollapsedChange={(path, collapsed) => {
          setFolds((current) => new Map(current).set(path, collapsed));
          observe("collapse", collapsed);
        }}
      />
    </div>
  );
}

const modules = ["timer", "distance", "hours", "index", "filter", "types", "sort", "calendar"];
const catalog = [
  ...changes,
  ...modules.flatMap((name) =>
    ["src", "tests"].map((folder) => ({
      path: `${folder}/trips/${name}.ts`,
      added: 2,
      removed: 1,
    })),
  ),
];

export function ReviewJumpExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const files = variant === views.scrolling.id ? catalog : changes;
  const [path, setPath] = useState(files[0]!.path);
  const current = useRef<HTMLSpanElement>(null);
  return (
    <Toolbar
      label={copy.changedFiles}
      actions={
        <ReviewJump
          files={files}
          labels={jumpLabels(locale)}
          onJump={(next) => {
            setPath(next);
            current.current?.focus();
            observe("jump", next);
          }}
        />
      }
    >
      <span ref={current} tabIndex={-1} dir="ltr">
        {path}
      </span>
    </Toolbar>
  );
}
