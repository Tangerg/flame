import * as stylex from "@stylexjs/stylex";
import { useState, type ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  FormDialog,
  type FormDialogProps,
  FormField,
  Input,
  Select,
  TextArea,
  vocab,
} from "@flame/ui";
import { MAX_PATHS, readPaths, type PathProblem } from "./paths";
import type { Destination, FileWatchState, Task } from "./useFileWatch";

// The backend's own limits.
const MAX_NAME = 200;
const MAX_INSTRUCTIONS = 16_384;

const PATH_EXAMPLE = "README.md\ndocs";

export function RuleEditor({
  t,
  task: { revision, rule, destinations },
  destinationName,
  current,
  feedback,
  watch: { busy, running, checking, cancel, configure },
  finalFocus,
}: {
  t: Translate;
  task: Extract<Task, { kind: "edit" }>;
  destinationName(destination: Destination): string;
  current?: string;
  feedback: ReactNode;
  watch: FileWatchState;
  finalFocus: FormDialogProps["finalFocus"];
}) {
  const [name, setName] = useState(rule?.title ?? "");
  const [paths, setPaths] = useState(rule?.paths.join("\n") ?? "");
  const [instructions, setInstructions] = useState(rule?.instructions ?? "");
  const [chosen, setChosen] = useState(0);
  const [refused, setRefused] = useState<PathProblem>();
  const destination = destinations[chosen]!;
  const folder = destination.workspace.split("/").at(-1) || "/";
  const complete = [name, paths, instructions].every((text) => text.trim());

  function submit() {
    const read = readPaths(paths, destination.workspace);
    if ("problem" in read) {
      setRefused(read.problem);
      return;
    }
    configure(revision, {
      ...destination,
      title: name.trim(),
      paths: read.paths,
      instructions,
    });
  }

  return (
    <FormDialog
      open
      size="lg"
      title={rule ? t("editor.title", { title: rule.title }) : t("follow")}
      feedback={feedback}
      submitLabel={t(rule ? "common.save" : "editor.start")}
      cancelLabel={t("common.cancel")}
      isPending={running && !checking}
      disabled={busy || !complete}
      finalFocus={finalFocus}
      onSubmit={submit}
      onClose={cancel}
    >
      <FormField label={t("editor.name")}>
        <Input
          value={name}
          maxLength={MAX_NAME}
          disabled={busy}
          onChange={(event) => setName(event.target.value)}
        />
      </FormField>
      <FormField
        label={t("paths")}
        hint={t("editor.paths.hint", { folder })}
        error={
          refused &&
          (refused.kind === "outside"
            ? t("editor.paths.outside", {
                path: refused.path,
                folder,
              })
            : t("editor.paths.many", {
                limit: MAX_PATHS,
                entered: refused.count,
              }))
        }
      >
        <TextArea
          value={paths}
          placeholder={PATH_EXAMPLE}
          disabled={busy}
          rows={3}
          onChange={(event) => {
            setPaths(event.target.value);
            setRefused(undefined);
          }}
          spellCheck={false}
          autoCorrect="off"
          autoCapitalize="none"
          {...stylex.props(vocab.mono, vocab.autosize)}
        />
      </FormField>
      <FormField
        label={t("instructions")}
        hint={
          destinations.length === 1 &&
          destination.targetSessionId === current &&
          t("editor.instructions.hint")
        }
      >
        <TextArea
          value={instructions}
          maxLength={MAX_INSTRUCTIONS}
          disabled={busy}
          rows={4}
          onChange={(event) => setInstructions(event.target.value)}
          {...stylex.props(vocab.autosize)}
        />
      </FormField>
      {destinations.length > 1 && (
        <FormField label={t("session")}>
          <Select
            disabled={busy}
            value={chosen}
            onValueChange={(next) => {
              setChosen(next);
              setRefused(undefined);
            }}
            options={destinations.map((option, value) => ({
              value,
              label: destinationName(option),
            }))}
          />
        </FormField>
      )}
    </FormDialog>
  );
}
