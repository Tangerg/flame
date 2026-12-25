import { useRef, useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  ChoiceList,
  ChoiceOption,
  FormDialog,
  FormField,
  FormGroup,
  Input,
  Metadata,
  TextArea,
} from "@flame/ui";
import { CommandNotice } from "./commandNotice";
import { running, type DialogProps } from "./dialogProps";
import { DocumentField } from "./documentField";
import type { DocumentReference } from "./documentReference";
import type { Claim, Input as Request, Method, Work } from "./operations";
import { newerDocument } from "./problems";
import { refusalCode, refusalText } from "./refusals";

/** As much as the knowledge base keeps of a deliverable. */
const MAX_TITLE = 128;
const MAX_NAME = 128;
const MAX_INSTRUCTIONS = 8192;
const MAX_CLAIMS = 16;

const firstCharacters = (text = "", count: number) =>
  [...text].slice(0, count).join("");

/** The document of an earlier acceptance, at its newest version. */
const keptDocument = (work?: Work): DocumentReference | undefined =>
  work?.artifact && {
    title: work.evidence?.title ?? work.title,
    render: undefined,
    artifact: {
      ...work.artifact,
      revision: newerDocument(work) ?? work.artifact.revision,
    },
  };

export type Acceptance = Omit<Request<"acceptWork">, "project">;

function explain(error: unknown, t: Translate) {
  switch (refusalCode(error)) {
    case "invalid_work":
      return t("accept.unavailable");
    case "revision_conflict":
      return t("accept.conflict");
    default:
      return refusalText(error, t);
  }
}

/**
 * Accepts a document that was made of conclusions, with the way it was made. An
 * earlier acceptance goes on with the newest version of its document.
 */
export function AcceptDialog({
  work,
  method = work?.method,
  claims,
  onAccept,
  ...dialog
}: DialogProps & {
  work?: Work;
  method?: Method;
  claims: readonly Claim[];
  onAccept(acceptance: Acceptance): void;
}) {
  const { command, t } = dialog;
  const usable = claims.filter(({ state }) => state === "current");
  const [id] = useState(() => work?.id ?? crypto.randomUUID());
  const titleField = useRef<HTMLInputElement>(null);
  const [kept] = useState(() => keptDocument(work));
  const [document, setDocument] = useState<DocumentReference | undefined>(kept);
  const [title, setTitle] = useState(work?.title ?? "");
  const [chosen, setChosen] = useState<string[]>(
    () => work?.claims.map(({ id }) => id) ?? [],
  );
  const [name, setName] = useState(method?.name ?? "");
  const [instructions, setInstructions] = useState(method?.instructions ?? "");
  const [sent, setSent] = useState(false);

  const named = title.trim() || firstCharacters(document?.title, MAX_TITLE);
  // One that no longer holds cannot be chosen, so it does not count either.
  const selected = usable.filter(({ id }) => chosen.includes(id));
  const claimProblem =
    selected.length === 0
      ? t("accept.claims.missing")
      : selected.length > MAX_CLAIMS
        ? t("accept.claims.many", { count: MAX_CLAIMS })
        : undefined;

  function submit() {
    setSent(true);
    if (!document || claimProblem || !name.trim() || !instructions.trim())
      return;
    onAccept({
      id,
      expectedRevision: work?.revision ?? 0,
      title: named,
      method: { name: name.trim(), instructions: instructions.trim() },
      claims: selected.map(({ id, revision }) => ({ id, revision })),
      artifact: document.artifact,
    });
  }
  const missing = (text: string, key: string) =>
    sent && !text.trim() ? t(key) : undefined;

  return (
    <FormDialog
      {...running(dialog)}
      size="lg"
      title={t(work ? "work.renew" : "accept")}
      description={t("accept.hint")}
      feedback={<CommandNotice command={command} explain={explain} t={t} />}
      submitLabel={t("accept.confirm")}
      initialFocus={kept && titleField}
      onSubmit={submit}
    >
      <DocumentField
        value={document}
        hint={
          document === kept && work && newerDocument(work) && t("accept.newest")
        }
        error={sent && !document && t("document.missing")}
        onValueChange={(document) => {
          command.dismiss();
          setDocument(document);
        }}
        t={t}
      />
      <FormField label={t("accept.title")} hint={t("accept.titleHint")}>
        <Input
          ref={titleField}
          value={title}
          maxLength={MAX_TITLE}
          placeholder={firstCharacters(document?.title, MAX_TITLE)}
          onChange={({ target }) => setTitle(target.value)}
        />
      </FormField>
      <FormGroup label={t("accept.claims")} error={sent && claimProblem}>
        {usable.length > 0 ? (
          <ChoiceList
            multiple
            aria-label={t("accept.claims")}
            values={usable.map(({ id }) => id)}
            value={selected.map(({ id }) => id)}
            onValueChange={setChosen}
          >
            {usable.map(({ id, statement = "" }) => (
              <ChoiceOption
                key={id}
                multiple
                value={id}
                selected={chosen.includes(id)}
                label={statement}
              >
                {statement}
              </ChoiceOption>
            ))}
          </ChoiceList>
        ) : (
          <Metadata>{t("accept.noClaims")}</Metadata>
        )}
      </FormGroup>
      <FormField
        label={t("accept.method")}
        error={missing(name, "accept.method.missing")}
      >
        <Input
          value={name}
          maxLength={MAX_NAME}
          onChange={({ target }) => setName(target.value)}
        />
      </FormField>
      <FormField
        label={t("accept.instructions")}
        hint={t("accept.instructionsHint")}
        error={missing(instructions, "accept.instructions.missing")}
      >
        <TextArea
          rows={4}
          value={instructions}
          maxLength={MAX_INSTRUCTIONS}
          onChange={({ target }) => setInstructions(target.value)}
        />
      </FormField>
    </FormDialog>
  );
}
