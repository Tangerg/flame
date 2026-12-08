import { useRef, useSyncExternalStore } from "react";
import {
  Button,
  CodeBlock,
  handoffFocus,
  ListRow,
  Metadata,
  PanelSection,
  RecordGroup,
  Toolbar,
  Alert,
  Icon,
} from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useCodeActionLabels } from "@/ui/index";
import { failureText } from "@/lib/rpcErrors";
import { type PackageOperations } from "@/features/plugins/adapters/packages";
import { type PluginCommandOutcome } from "@/features/plugins/adapters/pendingPluginCommands";

function CommandOutcome({ outcome }: { outcome: PluginCommandOutcome }) {
  const t = useT();
  const codeLabels = useCodeActionLabels();
  return (
    <div>
      <p role="status">{t(`packages.commands.${outcome.type}`, { id: outcome.key })}</p>
      {outcome.type === "confirmed" ? (
        <CodeBlock
          label={t("packages.commands.confirmed", { id: outcome.key })}
          labels={codeLabels}
        >
          {outcome.output}
        </CodeBlock>
      ) : outcome.type !== "retired" ? (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Description>
              {failureText(outcome.error, t("packages.commands.failed"))}
            </Alert.Description>
          </Alert.Content>
        </Alert>
      ) : null}
    </div>
  );
}

export function PendingCommands({
  operations,
}: {
  operations: Pick<PackageOperations, "pendingCommands" | "signal">;
}) {
  const t = useT();
  const commands = operations.pendingCommands;
  const panel = useRef<HTMLElement>(null);
  const snapshot = useSyncExternalStore(commands.subscribe, commands.snapshot);
  if (!snapshot) return null;
  const { read, observation } = snapshot;
  const checking = observation?.type === "checking";
  const disabled = checking || operations.signal.aborted;
  if (read.type === "ready" && read.commands.length === 0 && !observation) return null;
  return (
    <PanelSection
      ref={panel}
      tabIndex={-1}
      aria-label={t("packages.commands.title")}
      title={t("packages.commands.title")}
      description={t("packages.commands.explanation")}
      actions={
        read.type === "failed" && (
          <Button disabled={disabled} onClick={commands.refresh} variant="tertiary" size="sm">
            {t("packages.commands.refresh")}
          </Button>
        )
      }
    >
      {checking && <p role="status">{t("packages.commands.checking", { id: observation.key })}</p>}
      {read.type === "failed" ? (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Description>
              {failureText(read.error, t("packages.commands.failed"))}
            </Alert.Description>
          </Alert.Content>
        </Alert>
      ) : (
        <>
          {!checking && !read.commands.length && <Metadata>{t("packages.commands.none")}</Metadata>}
          <RecordGroup variant="list" hidden={!read.commands.length}>
            {read.commands.map((command) => (
              <ListRow
                key={command.idempotencyKey}
                role="group"
                aria-label={command.idempotencyKey}
              >
                <Metadata>{command.idempotencyKey}</Metadata>
                <Metadata>
                  {command.binding.method} · {command.binding.installationId} ·{" "}
                  {command.binding.digest}
                </Metadata>
                <Toolbar label={command.idempotencyKey}>
                  <Button
                    disabled={disabled}
                    onClick={(event) => {
                      handoffFocus(event.currentTarget, panel.current);
                      void commands.observe(command.idempotencyKey, "recover");
                    }}
                    variant="ghost"
                  >
                    {t("packages.commands.recover")}
                  </Button>
                  <Button
                    disabled={disabled}
                    onClick={(event) => {
                      handoffFocus(event.currentTarget, panel.current);
                      void commands.observe(command.idempotencyKey, "retire");
                    }}
                    variant="ghost"
                  >
                    {t("packages.commands.retire")}
                  </Button>
                </Toolbar>
              </ListRow>
            ))}
          </RecordGroup>
        </>
      )}
      {observation && !checking && <CommandOutcome outcome={observation} />}
    </PanelSection>
  );
}
