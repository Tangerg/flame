import { useEffect, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  CodeBody,
  CodeMenu,
  FileChanges,
  FileEdit,
  PatchPreview,
  ReaderDialog,
  ReviewBody,
  ReviewControls,
  ReviewJump,
  Toolbar,
  type ReviewFile,
  ReviewNote,
  ReviewNoteEditor,
  useReviewView,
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
] as const;

function jumpLabels(locale: LabLocale) {
  const copy = foundationMessages[locale];
  return {
    open: copy.goToFile,
    find: copy.findFile,
    clear: copy.clear,
    none: copy.noMatchingFiles,
  };
}

const oneFile = changes.slice(0, 1);

export function PatchPreviewExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const files =
    variant === views.list.id
      ? [
          changes[0],
          {
            path: "src/trips/nearest.ts",
            previous: { path: "src/trips/closest.ts", label: copy.renamedFrom },
          },
          changes[1],
        ]
      : oneFile;
  return <PatchPreview files={files} omitSingleHeading={variant === views.inline.id} />;
}

export function FileEditExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const after = source.slice(2, 6).join("\n") + "\n";
  const before =
    variant === views.newFile.id
      ? undefined
      : variant === views.unchanged.id
        ? after
        : after.replace(" * 60", "");
  return (
    <FileEdit
      path="src/trips/speed.ts"
      before={before}
      after={after}
      labels={{ created: copy.fileCreated, rewritten: copy.fileRewritten }}
    />
  );
}

export function FileChangesExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [opened, setOpened] = useState<readonly ReviewFile[]>();
  const origin = useRef<HTMLButtonElement>(null);
  const files: readonly ReviewFile[] =
    variant === views.oneFile.id
      ? oneFile
      : [
          ...changes,
          {
            path: "src/trips/nearest.ts",
            previous: { path: "src/trips/closest.ts", label: copy.renamedFrom },
          },
          ...(variant === views.compact.id
            ? []
            : [
                change("src/trips/display.ts", "return trip.name;", "return trip.name.trim();"),
                { path: "src/trips/legacy.ts", status: copy.fileDeleted, removed: 8, added: 0 },
                {
                  path: "tests/trips/display.ts",
                  status: copy.fileCreated,
                  added: 1,
                  removed: 0,
                  patch:
                    'diff --git a/tests/trips/display.ts b/tests/trips/display.ts\nnew file mode 100644\n--- /dev/null\n+++ b/tests/trips/display.ts\n@@ -0,0 +1 @@\n+expect(name).toBe("North");\n',
                },
              ]),
        ];
  function read(button: HTMLButtonElement, selected: readonly ReviewFile[]) {
    origin.current = button;
    setOpened(selected);
    observe("open", selected.length === 1 ? selected[0]!.path : selected.length);
  }
  return (
    <>
      <FileChanges
        title={
          files.length === 1
            ? copy.changedFiles
            : copy.filesChanged.replace("{count}", String(files.length))
        }
        totals={files.reduce(
          (total, file) => ({
            added: total.added + (file.added ?? 0),
            removed: total.removed + (file.removed ?? 0),
          }),
          { added: 0, removed: 0 },
        )}
        files={files.map((file) => ({
          ...file,
          onOpen: file.patch || file.previous ? (button) => read(button, [file]) : undefined,
        }))}
        moreLabel={(count) => copy.filesMore.replace("{count}", String(count))}
        review={{ label: copy.filesReview, onOpen: (button) => read(button, files) }}
      />
      <ReaderDialog
        open={!!opened}
        title={copy.changedFiles}
        finalFocus={origin}
        onClose={() => setOpened(undefined)}
        closeLabel={copy.close}
      >
        {opened && <PatchPreview files={opened} />}
      </ReaderDialog>
    </>
  );
}

export function ReviewControlsExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const view = useReviewView({ initial: { split: variant === views.split.id } });
  const files = variant === views.oneFile.id ? oneFile : changes;
  const collapsed = files.filter(view.isCollapsed).length;
  const previous = useRef({ split: view.split, collapsed });
  useEffect(() => {
    if (previous.current.collapsed !== collapsed) observe("collapsed", collapsed);
    if (previous.current.split !== view.split) observe("splitChange", view.split);
    previous.current = { split: view.split, collapsed };
  }, [view.split, collapsed, observe]);
  return (
    <div {...stylex.props(styles.reader)}>
      <Toolbar
        label={copy.changedFiles}
        actions={
          <ReviewControls
            view={view}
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
          />
        }
      >
        {copy.changedFiles}
      </Toolbar>
      <ReviewBody view={view} label={copy.changedFiles} files={files} />
    </div>
  );
}

const noteId = "minutes";
const annotated = changes.map((file, index): ReviewFile =>
  index === 0
    ? {
        ...file,
        notes: [{ id: noteId, lines: { side: "after", start: 1, end: 1 } }],
      }
    : file,
);

function useComment({ locale, variant, observe }: LabExampleProps, editor = false) {
  const copy = foundationMessages[locale];
  const view = useReviewView({ initial: { split: variant === views.split.id } });
  const [saved, setSaved] = useState(editor ? "" : copy.commentExample);
  const [editing, setEditing] = useState(editor);
  const draft = useRef(variant === views.empty.id ? "" : copy.commentExample);
  const detail = variant === views.editable.id ? "src/trips/speed.ts:1" : undefined;
  function edit() {
    draft.current = saved;
    view.focusNote(noteId);
    setEditing(true);
    observe("edit");
  }
  function finish(text: string) {
    setSaved(text);
    setEditing(false);
    if (text) view.focusNote(noteId);
  }
  const note = editing ? (
    <ReviewNoteEditor
      savedText={saved}
      text={draft.current}
      detail={detail}
      labels={{
        field: copy.commentLabel,
        placeholder: copy.commentHint,
        save: copy.commentSave,
        cancel: copy.cancel,
      }}
      isPending={variant === views.pending.id}
      takesFocus={view.takesFocus(noteId)}
      onTextChange={(text) => {
        draft.current = text;
        observe("textChange", text.length);
      }}
      onSave={(text) => {
        finish(text);
        observe("save", text.length);
      }}
      onCancel={() => {
        finish(saved);
        observe("cancel");
      }}
    />
  ) : saved ? (
    <ReviewNote
      detail={detail}
      takesFocus={view.takesFocus(noteId)}
      onEdit={edit}
      removal={{
        label: copy.commentRemove,
        remove() {
          finish("");
          observe("remove");
        },
      }}
    >
      {saved}
    </ReviewNote>
  ) : (
    <Button size="sm" variant="ghost" autoFocus onClick={edit}>
      {copy.commentHint}
    </Button>
  );
  return { view, note };
}

export function ReviewBodyExample(props: LabExampleProps) {
  const { view, note } = useComment(props);
  return (
    <div {...stylex.props(styles.reader)}>
      <ReviewBody
        view={view}
        label={foundationMessages[props.locale].changedFiles}
        files={annotated}
        renderNote={() => note}
      />
    </div>
  );
}

export function ReviewNoteExample(props: LabExampleProps) {
  return useComment(props).note;
}

export function ReviewNoteEditorExample(props: LabExampleProps) {
  return useComment(props, true).note;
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
