import * as stylex from "@stylexjs/stylex";
import { prettyJSON } from "@frame/sdk/json";
import {
  CodeBlock,
  Disclosure,
  Facts,
  ListRow,
  Notice,
  PanelSection,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  vocab,
} from "@flame/ui";
import type { PluginContribution } from "@flame/runtime-client/wire";
import {
  usePackages,
  useRequirements,
  type InstalledPackage,
  type PackageOperations,
} from "@/features/plugins/adapters/packages";
import { useT } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";
import { useCodeActionLabels } from "@/ui/index";
import { PointInspection } from "./PointInspection";

/** What a contribution needs from other plugins, and who provides it now. */
function Requirements({ contribution }: { contribution: PluginContribution }) {
  const t = useT();
  const bindings = useRequirements(contribution.source);
  const installed = usePackages();
  const provider = (id: string) =>
    installed.data?.find((installation) => installation.id === id)?.selected.title ?? id;
  return (
    <>
      {bindings.error && (
        <Notice
          status="warning"
          action={{ label: t("common.retry"), onClick: () => void bindings.refetch() }}
        >
          {failureText(bindings.error, t("common.failed"))}
        </Notice>
      )}
      <RecordGroup variant="list">
        {contribution.requirements.map(({ id, contract, optional }) => {
          const bound = bindings.data?.find((dependency) => dependency.id === id)?.bindings;
          return (
            <ListRow key={id}>
              <RecordSummary
                title={id}
                status={optional && <RecordMeta>{t("plugins.requirements.optional")}</RecordMeta>}
                description={contract}
              />
              {bound && (
                <RecordMeta tone={bound.length || optional ? "default" : "danger"}>
                  {bound.length
                    ? t("plugins.requirements.from", {
                        name: bound
                          .map(({ installationId }) => provider(installationId))
                          .join(", "),
                      })
                    : t("plugins.requirements.none")}
                </RecordMeta>
              )}
            </ListRow>
          );
        })}
      </RecordGroup>
    </>
  );
}

/** What its author, or someone looking for a fault, needs to know. */
export function PluginInternals({
  installation,
  operations,
}: {
  installation: InstalledPackage;
  operations: PackageOperations;
}) {
  const t = useT();
  const labels = useCodeActionLabels();
  const { release, selected, source } = installation;
  const manifest = t("plugins.manifest");
  const dependent = release.contributions.filter(({ requirements }) => requirements.length > 0);
  const mono = (text: string) => <span {...stylex.props(vocab.mono)}>{text}</span>;
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("common.technicalDetails")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <Facts
            layout="rows"
            values={[
              [t("plugins.id"), mono(selected.name)],
              [
                t("plugins.source"),
                mono(
                  source.kind === "catalog"
                    ? `${source.catalogId} · ${source.entryId}`
                    : source.sha256,
                ),
              ],
              [t("plugins.digest"), mono(selected.digest)],
            ]}
          />
          {dependent.length > 0 && (
            <PanelSection title={t("plugins.requirements")}>
              {dependent.map((contribution) => (
                <Requirements key={contribution.id} contribution={contribution} />
              ))}
            </PanelSection>
          )}
          <PointInspection installation={installation} operations={operations} />
          <CodeBlock label={manifest} caption={manifest} language="json" labels={labels}>
            {prettyJSON(installation)}
          </CodeBlock>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
