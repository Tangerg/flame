import type { ReactNode } from "react";
import { SnapshotStatus, type Translate } from "@flame/component-sdk";
import { BookOpen } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  ListRow,
  PanelSection,
  RecordButton,
  RecordExcerpt,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import type { ManagedSkill } from "@flame/runtime-client/wire";
import type { Listed, SkillsState } from "./useSkills";

interface ListProps {
  skills: SkillsState;
  /** The search, as it is compared. */
  query: string;
  onClear(): void;
  t: Translate;
}

interface Described {
  name: string;
  description: string;
}

export const matches = ({ name, description }: Described, query: string) =>
  `${name} ${description}`.toLocaleLowerCase().includes(query);

/** One list on its own: what could not be read, what it lacks, else its rows. */
function List<T extends Described>({
  skills: { reading, section },
  listed: { items, error },
  query,
  onClear,
  children,
  t,
}: ListProps & {
  listed: Listed<T>;
  children(shown: readonly T[]): ReactNode;
}) {
  const shown = items?.filter((item) => matches(item, query));
  return (
    <>
      <SnapshotStatus
        snapshot={{ ...reading, value: items, error }}
        failed={t("read.failed")}
        t={t}
      />
      {shown &&
        (shown.length ? (
          children(shown)
        ) : (
          <EmptyState
            icon={BookOpen}
            size={items?.length ? "compact" : "comfortable"}
            title={t(items?.length ? "empty.filtered" : `empty.${section}`)}
            action={
              Boolean(items?.length) && (
                <Button variant="tertiary" size="sm" onClick={onClear}>
                  {t("common.clearSearch")}
                </Button>
              )
            }
          />
        ))}
    </>
  );
}

export function Available(props: ListProps) {
  const { skills, t } = props;
  const { issues = [], ...available } = skills.lists!.available;
  return (
    <>
      <List {...props} listed={available}>
        {(shown) => (
          <RecordGroup variant="list" aria-label={t("section.available")}>
            {shown.map((skill) => (
              <RecordButton
                key={skill.id}
                onClick={({ currentTarget: row }) =>
                  skills.open({ kind: "skill", record: skill, row })
                }
              >
                <RecordSummary
                  title={skill.name}
                  status={<RecordMeta>{t(`scope.${skill.scope}`)}</RecordMeta>}
                  description={
                    <RecordExcerpt query={props.query}>
                      {skill.description}
                    </RecordExcerpt>
                  }
                />
              </RecordButton>
            ))}
          </RecordGroup>
        )}
      </List>
      {issues.length > 0 && !props.query && (
        <PanelSection title={t("issues")}>
          <RecordGroup variant="list">
            {issues.map(({ name, detail }) => (
              <ListRow key={`${name} ${detail}`}>
                <RecordHeading title={name} description={detail} />
              </ListRow>
            ))}
          </RecordGroup>
        </PanelSection>
      )}
    </>
  );
}

export function Proposals(props: ListProps) {
  const { skills, t } = props;
  return (
    <List {...props} listed={skills.lists!.proposals}>
      {(shown) => (
        <RecordGroup variant="list" aria-label={t("section.proposals")}>
          {shown.map((proposal) => (
            <RecordButton
              key={proposal.id}
              onClick={({ currentTarget: row }) =>
                skills.open({ kind: "proposal", record: proposal, row })
              }
            >
              <RecordSummary
                title={proposal.name}
                status={
                  proposal.revises && (
                    <RecordMeta>{t("proposal.revises")}</RecordMeta>
                  )
                }
                description={
                  <RecordExcerpt query={props.query}>
                    {proposal.description}
                  </RecordExcerpt>
                }
              />
            </RecordButton>
          ))}
        </RecordGroup>
      )}
    </List>
  );
}

export function Library({
  feedback,
  ...props
}: ListProps & {
  /** What came of the last command, beside the Skill it was about. */
  feedback: ReactNode;
}) {
  const { skills, t } = props;
  const rows = (group: readonly ManagedSkill[]) =>
    group.map((skill) => {
      const own = skills.sent?.id === skill.id;
      const action = skill.state === "active" ? "archive" : "restore";
      return (
        <ListRow key={skill.id}>
          <RecordHeading
            title={skill.name}
            description={
              <RecordExcerpt query={props.query}>
                {skill.description}
              </RecordExcerpt>
            }
            actions={
              <Button
                variant="ghost"
                aria-label={t(`${action}.named`, { name: skill.name })}
                disabled={skills.busy}
                focusableWhenDisabled
                isPending={own && skills.sent?.phase === "running"}
                onClick={() => skills.move(skill)}
              >
                {t(action)}
              </Button>
            }
          />
          {own && feedback}
        </ListRow>
      );
    });
  return (
    <List {...props} listed={skills.lists!.library}>
      {(shown) => {
        const { active = [], archived = [] } = Object.groupBy(
          shown,
          ({ state }) => state,
        );
        return (
          <>
            {active.length > 0 && (
              <RecordGroup variant="list" aria-label={t("section.library")}>
                {rows(active)}
              </RecordGroup>
            )}
            {archived.length > 0 && (
              <PanelSection title={t("archived")}>
                <RecordGroup variant="list">{rows(archived)}</RecordGroup>
              </PanelSection>
            )}
          </>
        );
      }}
    </List>
  );
}
