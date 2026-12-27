import { useState, type RefObject } from "react";
import type { Translate } from "@flame/component-sdk";
import { X } from "@flame/icons/react";
import {
  Button,
  Form,
  FormActions,
  FormField,
  FormGroup,
  Icon,
  Notice,
  RecordGroup,
  TextArea,
  Tooltip,
} from "@flame/ui";
import type { Opened } from "./address";
import { MAX_QUOTES, MAX_WORDS, type Draft } from "./draft";
import { EvidenceRow } from "./evidenceRow";
import type { Claim, Material } from "./operations";
import { evidencePlace, isSameQuote, type Quote } from "./passages";
import type { CommandState } from "./useCommand";

/** Writes a conclusion: what holds, why, and the passages that show it. */
export function ClaimEditor({
  draft,
  head,
  materials,
  command,
  field,
  onChange,
  onCite,
  onReplace,
  onOpen,
  onAccept,
  onDrop,
  t,
}: {
  draft: Draft | undefined;
  /** The newest version of the conclusion it revises. */
  head: Claim | undefined;
  materials: readonly Material[];
  command: CommandState;
  /** Where the writing starts. */
  field: RefObject<HTMLTextAreaElement | null>;
  onChange(change: Partial<Draft>): void;
  /** Goes to look for a passage. */
  onCite(): void;
  /** Goes to look for what stands there now. */
  onReplace(quote: Quote): void;
  onOpen(opened: Opened): void;
  onAccept(): void;
  onDrop(): void;
  t: Translate;
}) {
  const [sent, setSent] = useState(false);
  const { statement = "", reason = "", quotes = [], base = 0 } = draft ?? {};
  const materialOf = ({ documentId }: Quote) =>
    materials.find(({ id }) => id === documentId);
  const lapsed = quotes.filter(
    (quote) => quote.state === "changed" || !materialOf(quote),
  ).length;
  const problems = {
    statement: statement.trim() ? undefined : t("claim.statement.missing"),
    reason: reason.trim() ? undefined : t("claim.reason.missing"),
    evidence: quotes.length
      ? lapsed > 0
        ? t("claim.evidence.lapsed", { count: lapsed })
        : undefined
      : t("claim.evidence.missing"),
  };
  // An unanswered command may have made the newer version itself.
  const overtaken =
    head && head.revision !== base && !command.busy ? head.revision : undefined;

  return (
    <Form
      onSubmit={(event) => {
        event.preventDefault();
        setSent(true);
        if (Object.values(problems).every((problem) => !problem)) onAccept();
      }}
    >
      {overtaken !== undefined && (
        <Notice
          status="warning"
          action={{
            label: t("claim.overtaken.go"),
            onClick: () => onChange({ base: overtaken }),
          }}
        >
          {t("claim.overtaken")}
        </Notice>
      )}
      <FormField
        label={t("claim.statement")}
        error={sent ? problems.statement : undefined}
      >
        <TextArea
          ref={field}
          rows={2}
          maxLength={MAX_WORDS}
          value={statement}
          onChange={({ target }) => onChange({ statement: target.value })}
        />
      </FormField>
      <FormField
        label={t("claim.reason")}
        error={sent ? problems.reason : undefined}
      >
        <TextArea
          rows={3}
          maxLength={MAX_WORDS}
          value={reason}
          onChange={({ target }) => onChange({ reason: target.value })}
        />
      </FormField>
      <FormGroup
        label={t("claim.evidence")}
        hint={problems.evidence}
        error={sent ? problems.evidence : undefined}
      >
        {quotes.length > 0 && (
          <RecordGroup variant="list">
            {quotes.map((quote) => (
              <EvidenceRow
                key={JSON.stringify(quote)}
                quote={quote}
                material={materialOf(quote)}
                onOpen={() => onOpen(evidencePlace(quote))}
                actions={
                  <>
                    {quote.state === "changed" && materialOf(quote) && (
                      <Button
                        variant="tertiary"
                        size="sm"
                        onClick={() => onReplace(quote)}
                      >
                        {t("claim.evidence.replace")}
                      </Button>
                    )}
                    <Tooltip.Button
                      aria-label={t("claim.evidence.remove")}
                      variant="ghost"
                      size="sm"
                      isIconOnly
                      onClick={() =>
                        onChange({
                          quotes: quotes.filter(
                            (kept) => !isSameQuote(kept, quote),
                          ),
                        })
                      }
                    >
                      <Icon glyph={X} />
                    </Tooltip.Button>
                  </>
                }
                t={t}
              />
            ))}
          </RecordGroup>
        )}
        {quotes.length < MAX_QUOTES && (
          <div>
            <Button variant="tertiary" onClick={onCite}>
              {t(quotes.length ? "claim.cite.more" : "claim.cite")}
            </Button>
          </div>
        )}
      </FormGroup>
      <FormActions
        label={t("claim")}
        auxiliaryAction={
          <Button variant="ghost" disabled={command.running} onClick={onDrop}>
            {t("draft.drop")}
          </Button>
        }
      >
        <Button
          type="submit"
          variant="primary"
          isPending={command.running}
          disabled={command.busy || overtaken !== undefined}
          focusableWhenDisabled
        >
          {t("claim.accept")}
        </Button>
      </FormActions>
    </Form>
  );
}
