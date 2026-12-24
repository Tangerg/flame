import { useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { useTranslator, type PluginComponentProps } from "@flame/component-sdk";
import { BookOpen } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  FilterBar,
  Notice,
  PanelHeader,
  RecordMeta,
  RecordPanel,
  SearchField,
  SegmentedControl,
  selectAllInReader,
  vocab,
} from "@flame/ui";
import { ProposalDocument, SkillDocument } from "./document";
import { Available, Library, matches, Proposals } from "./lists";
import { SECTIONS, useSkills } from "./useSkills";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const LISTS = { available: Available, proposals: Proposals, library: Library };

export function Skills({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const skills = useSkills(context, t);
  const { workspaceId, section, reading, lists, opened, sent } = skills;
  const [search, setSearch] = useState("");
  const query = search.trim().toLocaleLowerCase();
  const field = useRef<HTMLInputElement>(null);
  const instructions = useRef<HTMLElement>(null);
  const waiting = lists?.proposals.items?.length ?? 0;

  const feedback = skills.unanswered ? (
    <Notice
      status="warning"
      title={t("common.commandUnknown")}
      action={{
        label: t("common.checkResult"),
        onClick: () => sent?.check(),
        isPending: sent?.phase === "checking",
      }}
    >
      {sent?.problem?.text}
    </Notice>
  ) : (
    // A record that left its list says so itself.
    sent?.phase === "refused" &&
    !opened?.left && (
      <Notice status="danger" title={sent.problem?.title}>
        {sent.problem?.text}
      </Notice>
    )
  );
  // A refused change is told beside the Skill it was about.
  const beside =
    section === "library" &&
    lists?.library.items?.some(
      (skill) => skill.id === sent?.id && matches(skill, query),
    );
  const List = LISTS[section];

  return (
    <RecordPanel
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      view={`${section} ${query}`}
      onKeyDown={(event) => {
        if (instructions.current)
          selectAllInReader(event, instructions.current);
      }}
      controls={
        <FilterBar
          label={t("controls.label")}
          search={
            <SearchField
              ref={field}
              aria-label={t("search")}
              placeholder={t("search")}
              clearLabel={t("common.clearSearch")}
              disabled={lists?.off}
              value={search}
              onValueChange={setSearch}
            />
          }
        >
          <SegmentedControl
            aria-label={t("section.label")}
            disabled={lists?.off}
            value={section}
            onValueChange={skills.setSection}
          >
            {SECTIONS.map((value) => (
              <SegmentedControl.Item key={value} value={value}>
                {t(`section.${value}`)}
                {value === "proposals" && waiting > 0 && (
                  <RecordMeta>{waiting}</RecordMeta>
                )}
              </SegmentedControl.Item>
            ))}
          </SegmentedControl>
        </FilterBar>
      }
      opened={
        opened && {
          id: opened.record.id,
          row: opened.row,
          title: opened.record.name,
          backLabel: t("document.back"),
          onBack: skills.close,
          actions:
            opened.kind === "proposal" &&
            !opened.left &&
            (["reject", "approve"] as const).map((decision) => (
              <Button
                key={decision}
                variant={decision === "approve" ? "primary" : "tertiary"}
                disabled={skills.busy}
                focusableWhenDisabled
                isPending={
                  sent?.phase === "running" && sent.decision === decision
                }
                onClick={() => skills.review(opened.record, decision)}
              >
                {t(decision)}
              </Button>
            )),
          children: (
            <>
              {opened.left && (
                <Notice status="warning">{t(`left.${opened.kind}`)}</Notice>
              )}
              {opened.kind === "proposal" ? (
                <ProposalDocument
                  context={context}
                  proposal={opened.record}
                  instructionsRef={instructions}
                  t={t}
                />
              ) : (
                <SkillDocument
                  context={context}
                  skill={opened.record}
                  instructionsRef={instructions}
                  t={t}
                />
              )}
            </>
          ),
        }
      }
      feedback={
        <>
          <p role="status" {...stylex.props(vocab.spoken)}>
            {skills.said}
          </p>
          {reading.error && (
            <Notice
              status="danger"
              title={t(lists ? "common.outOfDate" : "read.failed")}
              action={{
                label: t("common.retry"),
                onClick: reading.reload,
                isPending: reading.loading,
              }}
            >
              {reading.error}
            </Notice>
          )}
          {(opened || !beside) && feedback}
        </>
      }
    >
      {!lists && !reading.error && <p role="status">{t("common.loading")}</p>}
      {lists &&
        (lists.off ? (
          <EmptyState
            icon={BookOpen}
            title={t("off.title")}
            sub={t("off.sub")}
          />
        ) : section !== "library" && !workspaceId ? (
          <EmptyState icon={BookOpen} title={t("folder.none")} />
        ) : (
          <List
            skills={skills}
            query={query}
            onClear={() => {
              setSearch("");
              field.current?.focus();
            }}
            feedback={beside && feedback}
            t={t}
          />
        ))}
    </RecordPanel>
  );
}
