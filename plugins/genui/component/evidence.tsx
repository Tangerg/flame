import { useEffect, useRef, useState } from "react";
import { type Translate } from "@flame/component-sdk";
import { Disclosure, Metadata, RecordBody, RecordHeading } from "@flame/ui";
import { z } from "zod3";
import type { EvidenceLocation } from "../contracts/catalog";

const readEvidence = z.object({
  document: z.object({
    id: z.string(),
    project: z.string().optional(),
    revision: z.number().int().safe(),
    title: z.string(),
  }),
  page: z.number().int().safe(),
  text: z.string(),
});

type EvidenceContent = { title: string; text: string };
export type ReadEvidenceSource = (
  signal: AbortSignal,
) => Promise<EvidenceContent>;

export function readExactSource(
  output: string | undefined,
  source: EvidenceLocation,
): EvidenceContent {
  if (output === undefined) throw new Error("genui: source read has no output");
  const read = readEvidence.parse(JSON.parse(output));
  if (
    read.document.id !== source.documentId ||
    read.document.project !== source.project ||
    read.document.revision !== source.revision ||
    read.page !== source.page
  )
    throw new Error(
      "genui: source read returned a different document, revision, or page",
    );
  return { title: read.document.title, text: read.text };
}

export function evidencePosition(source: EvidenceLocation, t: Translate) {
  return t(
    source.firstLine === source.lastLine ? "evidence.line" : "evidence.range",
    {
      revision: source.revision,
      page: source.page,
      start: source.firstLine,
      end: source.lastLine,
    },
  );
}

export function EvidenceSource({
  read,
  t,
}: {
  read: ReadEvidenceSource;
  t: Translate;
}) {
  const [state, setState] = useState<
    | { phase: "loading" | "unavailable" }
    | { phase: "loaded"; content: EvidenceContent }
  >();
  const current = useRef<AbortController>(undefined);
  useEffect(() => () => current.current?.abort(), []);
  return (
    <Disclosure
      onOpenChange={(open) => {
        current.current?.abort();
        if (!open) return;
        const controller = new AbortController();
        current.current = controller;
        setState({ phase: "loading" });
        void read(controller.signal).then(
          (content) => {
            if (!controller.signal.aborted)
              setState({ phase: "loaded", content });
          },
          () => {
            if (!controller.signal.aborted) setState({ phase: "unavailable" });
          },
        );
      }}
    >
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("evidence.open")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          {state?.phase === "loading" && (
            <Metadata role="status">{t("evidence.loading")}</Metadata>
          )}
          {state?.phase === "unavailable" && (
            <Metadata role="alert">{t("evidence.unavailable")}</Metadata>
          )}
          {state?.phase === "loaded" && (
            <>
              <RecordHeading title={state.content.title} />
              <RecordBody>{state.content.text}</RecordBody>
            </>
          )}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
