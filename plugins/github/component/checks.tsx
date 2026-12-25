import type { ReactNode } from "react";
import { codeLabels, type Translate } from "@flame/component-sdk";
import {
  CodeBlock,
  Disclosure,
  Facts,
  formatDuration,
  Link,
  ListRow,
  Metadata,
  PanelSection,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  RecordSummary,
  vocab,
} from "@flame/ui";
import * as stylex from "@stylexjs/stylex";
import type { Recheck, Version, Work } from "./operations";

type Standing = "failed" | "running" | "fine" | "other";

interface Check {
  key: string;
  name: string;
  standing: Standing;
  word: string;
  /** Its page on GitHub. */
  url?: string;
  /** What ran here, in a copy of the commit. */
  local?: {
    command: string;
    exitCode?: number;
    duration?: string;
    output?: string;
    outputIsCut?: boolean;
  };
}

const GITHUB: Readonly<Record<string, Standing>> = {
  success: "fine",
  neutral: "fine",
  skipped: "fine",
  failure: "failed",
  timed_out: "failed",
  startup_failure: "failed",
  action_required: "failed",
  in_progress: "running",
  queued: "running",
  pending: "running",
  requested: "running",
  waiting: "running",
};

const PROJECT: Readonly<Record<string, Standing>> = {
  passed: "fine",
  pending: "running",
  failed: "failed",
  timed_out: "failed",
  unavailable: "failed",
};

const RECHECK: Readonly<Record<Recheck["status"], Standing>> = {
  clean: "fine",
  pending: "running",
  issues: "failed",
  failed: "failed",
};

/** GitHub adds words of its own; one without a translation stands as it is. */
function wordOf(kind: string, state: string, t: Translate) {
  const key = `${kind}.${state}`;
  const word = t(key);
  return word === key ? state.replaceAll("_", " ") : word;
}

export const githubChecks = (
  runs: readonly Pick<
    Work["checks"][number],
    "conclusion" | "id" | "name" | "status" | "url"
  >[],
  t: Translate,
): Check[] =>
  runs.map(({ id, name, conclusion, status, url }) => {
    const state = conclusion || status;
    return {
      key: String(id),
      name,
      standing: GITHUB[state] ?? "other",
      word: wordOf("check", state, t),
      url,
    };
  });

export function localChecks(
  { status, diagnostic, project }: Recheck,
  locale: string,
  t: Translate,
): Check[] {
  return [
    {
      key: "diff",
      name: t("check.diff"),
      standing: RECHECK[status],
      word: t(`recheck.${status}`),
      local: { command: "git diff --check", output: diagnostic },
    },
    ...(project?.checks ?? []).map((check): Check => {
      const { name, command, exitCode, durationMillis } = check;
      return {
        key: `project ${name}`,
        name,
        standing: PROJECT[check.status] ?? "other",
        word: wordOf("check", check.status, t),
        local: {
          command,
          exitCode: exitCode === undefined ? undefined : Number(exitCode),
          duration:
            durationMillis === undefined
              ? undefined
              : formatDuration(locale, Number(durationMillis)),
          output: check.log,
          outputIsCut: check.logTruncated,
        },
      };
    }),
  ];
}

const ORDER: readonly Standing[] = ["failed", "running", "other"];

/** Whatever needs a look first. The checks without a problem wait behind their number. */
export function CheckList({
  checks,
  t,
}: {
  checks: readonly Check[];
  t: Translate;
}) {
  const fine = checks.filter(({ standing }) => standing === "fine");
  return (
    <RecordGroup variant="list">
      {ORDER.flatMap((wanted) =>
        checks
          .filter(({ standing }) => standing === wanted)
          .map((check) => <CheckRow key={check.key} check={check} t={t} />),
      )}
      {fine.length > 0 && (
        <ListRow>
          <Disclosure>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                <RecordSummary
                  title={t("checks.fine", { count: fine.length })}
                />
                <Disclosure.Indicator />
              </Disclosure.Trigger>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                <Facts
                  layout="rows"
                  values={fine.map(({ name, word, url, local }) => [
                    name,
                    url ? (
                      <ExternalLink href={url} quiet>
                        {word}
                      </ExternalLink>
                    ) : (
                      [word, local?.duration].filter(Boolean).join(" · ")
                    ),
                  ])}
                />
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        </ListRow>
      )}
    </RecordGroup>
  );
}

/** What the project and GitHub made of the version. */
export function Checks({
  work: { checks, checksPartial, url },
  selected: { recheck },
  locale,
  t,
}: {
  work: Work;
  selected: Version;
  locale: string;
  t: Translate;
}) {
  const known = [
    ...(recheck ? localChecks(recheck, locale, t) : []),
    ...githubChecks(checks, t),
  ];
  return (
    <PanelSection title={t("checks")}>
      {known.length > 0 ? (
        <CheckList checks={known} t={t} />
      ) : (
        <Metadata>{t("checks.empty")}</Metadata>
      )}
      {checksPartial && (
        <Metadata>
          <ExternalLink href={`${url}/checks`}>
            {t("checks.partial")}
          </ExternalLink>
        </Metadata>
      )}
    </PanelSection>
  );
}

function CheckRow({ check, t }: { check: Check; t: Translate }) {
  const { name, word, standing, url, local } = check;
  const status = (
    <RecordMeta tone={standing === "failed" ? "danger" : undefined}>
      {word}
    </RecordMeta>
  );
  if (!local?.output)
    return (
      <ListRow>
        <RecordHeading
          title={url ? <ExternalLink href={url}>{name}</ExternalLink> : name}
          status={status}
          description={local && <Command>{local.command}</Command>}
        />
      </ListRow>
    );
  return (
    <ListRow>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            <RecordSummary
              title={name}
              status={status}
              description={<Command>{local.command}</Command>}
            />
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <CodeBlock
              label={t("check.output")}
              caption={t("check.output")}
              labels={codeLabels(t)}
            >
              {local.output}
            </CodeBlock>
            {local.outputIsCut && <Metadata>{t("output.cut")}</Metadata>}
            {local.exitCode !== undefined && (
              <Facts
                layout="rows"
                values={[
                  [t("fact.exitCode"), String(local.exitCode)],
                  [t("fact.duration"), local.duration],
                ]}
              />
            )}
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </ListRow>
  );
}

const Command = ({ children }: { children: string }) => (
  <code {...stylex.props(vocab.mono)}>{children}</code>
);

const QUIET = { color: "inherit", fontWeight: "inherit" };

export const ExternalLink = ({
  href,
  quiet = false,
  children,
}: {
  href: string;
  /** Reads like the words around it. */
  quiet?: boolean;
  children: ReactNode;
}) => (
  <Link
    href={href}
    target="_blank"
    rel="noopener noreferrer"
    style={quiet ? QUIET : undefined}
  >
    {children}
    <Link.Icon />
  </Link>
);
