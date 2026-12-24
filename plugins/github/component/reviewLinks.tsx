import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
} from "react";
import {
  bindOperations,
  failureText,
  type WorkbenchContext,
  type useTranslator,
} from "@flame/component-sdk";
import { compareJSONNumbers } from "@frame/sdk/json";
import {
  Button,
  FormActions,
  FormField,
  PanelSection,
  TextArea,
} from "@flame/ui";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";

const read = "flame.github/project-review-links.v1";
const write = "flame.github/set-project-review-links.v1";
type Reference = MethodInputs["flame.github/review-work.v1"];
type Links = MethodOutputs[typeof read];
type Translation = ReturnType<typeof useTranslator>;

export function parseReviewReference(value: string): Reference | undefined {
  const match =
    /^([\w.-]+\/[\w.-]+)#([1-9][0-9]*)(?:@([a-f0-9]+:[a-f0-9]+))?$/iu.exec(
      value,
    );
  if (!match) return;
  const number = Number(match[2]);
  if (Number.isSafeInteger(number))
    return { repository: match[1]!, number, revision: match[3] };
}

export function reviewReference({
  repository,
  number,
  revision,
}: Reference): string {
  return repository + "#" + String(number) + (revision ? "@" + revision : "");
}

export function ProjectReviewLinks({
  context,
  projectId,
  openReview,
  t,
}: {
  context: WorkbenchContext;
  projectId: string;
  openReview(reference: Reference): void;
  t: Translation;
}) {
  const operations = useMemo(() => {
    if (!context.binding)
      throw new Error("GitHub Reviews requires its own contribution");
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      {
        scope: "installation",
        reference: context.binding.installationId,
      },
    );
  }, [context]);
  const author = useMemo(
    () => operations.authoring("github-review-links/" + projectId),
    [operations, projectId],
  );
  const [links, setLinks] = useState<Links>();
  const [draft, edit] = useState<{
    text: string;
    revision: Links["revision"];
  }>();
  const [error, setError] = useState<unknown>();
  useSyncExternalStore(author.subscribeCommands, author.commandsVersion);
  const original = author.originalCommand();

  const refresh = useCallback(
    async (signal: AbortSignal) => {
      try {
        const next = await operations.query(read, { projectId }, signal);
        if (!signal.aborted)
          setLinks((previous) =>
            previous && compareJSONNumbers(previous.revision, next.revision) > 0
              ? previous
              : next,
          );
      } catch (cause) {
        if (!signal.aborted) setError(cause);
      }
    },
    [operations, projectId],
  );

  useEffect(() => {
    const observer = new AbortController();
    void refresh(observer.signal);
    return () => observer.abort();
  }, [refresh]);

  async function settle(start: () => Promise<unknown> | undefined) {
    setError(undefined);
    try {
      const attempt = start();
      if (!attempt) return;
      await attempt;
      if (context.signal.aborted) return;
      edit(undefined);
      await refresh(context.signal);
    } catch (cause) {
      if (!context.signal.aborted) setError(cause);
    }
  }

  return (
    <PanelSection title={t("links")}>
      {error !== undefined && <p role="alert">{failureText(error, t)}</p>}
      {links && links.links.length > 0 && (
        <ul>
          {links.links.map((reference) => (
            <li key={reviewReference(reference)}>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => openReview(reference)}
              >
                {reviewReference(reference)}
              </Button>
            </li>
          ))}
        </ul>
      )}
      {original?.state === "recoverable" && (
        <Button onClick={() => void settle(original.recover)} variant="ghost">
          {t("recover")}
        </Button>
      )}
      {draft ? (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (original) return;
            const references = draft.text
              .split("\n")
              .map((line) => line.trim())
              .filter(Boolean);
            const parsed: Reference[] = [];
            for (const reference of references) {
              const link = parseReviewReference(reference);
              if (!link) {
                setError(t("linksInvalid"));
                return;
              }
              parsed.push(link);
            }
            void settle(() =>
              author.submit(write, {
                projectId,
                revision: draft.revision,
                links: parsed,
              }),
            );
          }}
        >
          <FormField label={t("linksLabel")}>
            <TextArea
              value={draft.text}
              onChange={(event) => edit({ ...draft, text: event.target.value })}
              disabled={original !== undefined}
            />
          </FormField>
          <FormActions label={t("linksEdit")}>
            <Button
              type="button"
              onClick={() => {
                edit(undefined);
                setError(undefined);
                void refresh(context.signal);
              }}
              disabled={original !== undefined}
              variant="ghost"
            >
              {t("common.cancel")}
            </Button>
            <Button
              type="submit"
              disabled={original !== undefined}
              variant="ghost"
              isPending={original?.state === "active"}
            >
              {t("common.save")}
            </Button>
          </FormActions>
        </form>
      ) : (
        <Button
          disabled={!links || original !== undefined}
          onClick={() =>
            links &&
            edit({
              text: links.links.map(reviewReference).join("\n"),
              revision: links.revision,
            })
          }
          variant="ghost"
          size="sm"
        >
          {t("linksEdit")}
        </Button>
      )}
    </PanelSection>
  );
}
