import { useRef, type ReactNode } from "react";
import { type Translate } from "@flame/component-sdk";

import {
  FormSection,
  Disclosure,
  Facts,
  ListRow,
  RecordBody,
  RecordButton,
  RecordHeading,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import { type SkillRecord } from "./types";
// The tab already names proposals and available Skills, and Active is the resting
// lifecycle; only an archived Skill or a Skill's scope adds information.
function skillStatus(item: SkillRecord, t: Translate): ReactNode {
  if ("state" in item)
    return (
      item.state === "archived" && (
        <RecordMeta>{t("lifecycle.archived")}</RecordMeta>
      )
    );
  if ("scope" in item)
    return <RecordMeta>{t(`scope.${item.scope}`)}</RecordMeta>;
  return undefined;
}

// Each record kind carries a different subset of these facts; absent ones stay empty.
function skillFacts(
  item: SkillRecord,
  review: boolean,
  t: Translate,
): Array<[string, string | undefined]> {
  const installation =
    "author" in item
      ? item.author
      : "release" in item
        ? item.release
        : undefined;
  return [
    [t("fact.scope"), "scope" in item ? t(`scope.${item.scope}`) : undefined],
    [t("fact.revision"), item.version],
    [t("fact.installation"), installation?.installationId],
    [t("fact.release"), "release" in item ? item.release?.release : undefined],
    [t("fact.origin"), "origin" in item ? item.origin : undefined],
    [
      t("fact.sourceSession"),
      "sourceSessionId" in item ? item.sourceSessionId : undefined,
    ],
    [
      t("fact.revises"),
      review ? String("revises" in item && item.revises === true) : undefined,
    ],
  ];
}

export function SkillRow({
  item,
  review,
  read,
  feedback,
  children,
  t,
}: {
  item: SkillRecord;
  review: boolean;
  read?: { disabled: boolean; onOpen: (origin: HTMLElement) => void };
  feedback?: ReactNode;
  children?: ReactNode;
  t: Translate;
}) {
  const element = useRef<HTMLElement>(null);
  const status = review ? undefined : skillStatus(item, t);
  const summary = (
    <RecordSummary
      title={item.name}
      description={item.description}
      status={status}
    />
  );
  if (read)
    return (
      <RecordButton
        ref={(node) => {
          element.current = node;
        }}
        disabled={read.disabled}
        onClick={(event) => read.onOpen(event.currentTarget)}
      >
        {summary}
      </RecordButton>
    );
  if ("state" in item)
    return (
      <ListRow ref={element} data-focus-unit="">
        <RecordHeading
          title={item.name}
          description={item.description}
          status={status}
          actions={children}
        />
        {feedback}
      </ListRow>
    );
  return (
    <ListRow>
      <Disclosure
        ref={(node) => {
          element.current = node;
        }}
      >
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {summary}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
          {children}
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            {"instructions" in item && (
              <FormSection title={t("instructions.heading")}>
                <RecordBody>{item.instructions}</RecordBody>
              </FormSection>
            )}
            <Facts values={skillFacts(item, review, t)} />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </ListRow>
  );
}
