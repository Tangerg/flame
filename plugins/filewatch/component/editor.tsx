import * as stylex from "@stylexjs/stylex";
import {
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
  type RefObject,
} from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  FormField,
  Input,
  ListBox,
  Modal,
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
  opener,
}: {
  t: Translate;
  task: Extract<Task, { kind: "edit" }>;
  destinationName(destination: Destination): string;
  current?: string;
  feedback: ReactNode;
  watch: FileWatchState;
  opener: RefObject<HTMLElement | null>;
}) {
  const [name, setName] = useState(rule?.title ?? "");
  const [paths, setPaths] = useState(rule?.paths.join("\n") ?? "");
  const [instructions, setInstructions] = useState(rule?.instructions ?? "");
  const [chosen, setChosen] = useState(0);
  const [refused, setRefused] = useState<PathProblem>();
  const nameElement = useRef<HTMLInputElement>(null);
  const pathsElement = useRef<HTMLTextAreaElement>(null);
  const destination = destinations[chosen]!;
  const folder = destination.workspace.split("/").at(-1) || "/";
  const complete = [name, paths, instructions].every((text) => text.trim());

  function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || !complete) return;
    const read = readPaths(paths, destination.workspace);
    if ("problem" in read) {
      setRefused(read.problem);
      pathsElement.current?.focus();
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
    <Modal open onOpenChange={(open) => !open && cancel()}>
      <Modal.Backdrop
        isDismissable={!running}
        isKeyboardDismissDisabled={running}
      >
        <Modal.Container
          size="lg"
          initialFocus={nameElement}
          finalFocus={opener}
        >
          <Modal.Dialog>
            <form onSubmit={submit} style={{ display: "contents" }}>
              <Modal.CloseTrigger
                aria-label={t("editor.close")}
                disabled={running}
              />
              <Modal.Header>
                <Modal.Heading>
                  {rule
                    ? t("editor.title", { title: rule.title })
                    : t("follow")}
                </Modal.Heading>
              </Modal.Header>
              <Modal.Body>
                {feedback}
                <FormField label={t("editor.name")}>
                  <Input
                    ref={nameElement}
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
                    ref={pathsElement}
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
                  <DestinationField
                    label={t("session")}
                    names={destinations.map(destinationName)}
                    chosen={chosen}
                    disabled={busy}
                    onChange={(next) => {
                      setChosen(next);
                      setRefused(undefined);
                    }}
                  />
                )}
              </Modal.Body>
              <Modal.Footer>
                <Button variant="tertiary" disabled={running} onClick={cancel}>
                  {t("common.cancel")}
                </Button>
                <Button
                  variant="primary"
                  type="submit"
                  disabled={busy || !complete}
                  isPending={running && !checking}
                >
                  {t(rule ? "common.save" : "editor.start")}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}

function DestinationField({
  label,
  names,
  chosen,
  disabled,
  onChange,
}: {
  label: string;
  names: readonly string[];
  chosen: number;
  disabled: boolean;
  onChange(chosen: number): void;
}) {
  return (
    <FormField label={label}>
      <Select
        value={String(chosen)}
        disabled={disabled}
        onValueChange={(value) => value !== null && onChange(Number(value))}
        items={names.map((name, index) => ({
          value: String(index),
          label: name,
        }))}
      >
        <Select.Trigger aria-label={label}>
          <Select.Value />
          <Select.Indicator />
        </Select.Trigger>
        <Select.Popover>
          <ListBox>
            {(option) => (
              <ListBox.Item id={option.value} textValue={option.label}>
                {option.label}
                <ListBox.ItemIndicator />
              </ListBox.Item>
            )}
          </ListBox>
        </Select.Popover>
      </Select>
    </FormField>
  );
}
