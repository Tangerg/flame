import * as stylex from "@stylexjs/stylex";
import { motion } from "motion/react";
import { type ReactNode } from "react";
import { Button, vocab } from "@flame/ui";
import { isLoopbackEndpoint } from "@flame/runtime-client";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { useAgent } from "@/features/agent/public/agent";
import { RuntimeLocation } from "@/features/connection/public/runtimeLocation";
import { useProjects } from "@/features/projects/public/projects";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { AgentTrayRow } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { type IconName } from "@/ui/icons/index";
import { PathLabel } from "@/ui/atoms/path-label";
import { FolderPicker } from "./FolderPicker";
import { PlaceMenu } from "./PlaceMenu";
import { useSessionEnvironment } from "./SessionEnvironment";
import { useFolderName, useStartingPlace, type StartingPlace } from "./startingPlace";

const styles = stylex.create({
  // Text starts where the other tray rows start; a button's fill bleeds past it.
  row: {
    display: "flex",
    alignItems: "center",
    minWidth: 0,
    gap: space.s1,
    paddingInline: space.s1,
    paddingBlock: space.s1,
  },
  trigger: {
    "--button-fg": color.muted,
    maxWidth: "min(50%, 20rem)",
    paddingBlock: 0,
    paddingInline: space.s2,
    gap: space.s1_5,
    fontWeight: weight.regular,
  },
  choose: { "--button-fg": color.accentSoftForeground },
  fact: {
    display: "flex",
    alignItems: "center",
    minWidth: 0,
    minHeight: "var(--control-height-sm)",
    gap: space.s1_5,
    paddingInline: space.s2,
    color: color.muted,
  },
});

function Fact({
  icon,
  label,
  title = label,
  children,
}: {
  icon: IconName;
  label: string;
  title?: string;
  children: ReactNode;
}) {
  const { disclosureTransition } = useMotion();
  return (
    <motion.span
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={disclosureTransition}
      title={title}
      {...stylex.props(styles.fact, typeStep.uiSm)}
    >
      <Icon name={icon} size="sm" className={stylex.props(vocab.hold).className} />
      <span className="sr-only">{label}</span>
      <bdi {...stylex.props(vocab.truncate)}>{children}</bdi>
    </motion.span>
  );
}

/** Where a new session will work. It folds away behind the composer once the work starts. */
export function ComposerEnvironment({ shown }: { shown: boolean }) {
  const place = useStartingPlace();
  return (
    <AgentTrayRow shown={shown && !!place}>
      {place && <EnvironmentRow place={place} />}
    </AgentTrayRow>
  );
}

function EnvironmentRow({ place }: { place: StartingPlace }) {
  const t = useT();
  const { folder, projectId, fixed } = place;
  const name = useFolderName(folder);
  const { connection, onThisComputer, checkout, checkoutLabel } = useSessionEnvironment(
    folder?.workspaceId,
  );
  const elsewhere = connection && !onThisComputer && !isLoopbackEndpoint(connection.endpoint);
  return (
    <div role="group" aria-label={t("session.environment.label")} {...stylex.props(styles.row)}>
      {!fixed ? (
        <FolderPicker place={place} placement="top start">
          {(menu, props) => (
            <Button
              {...props}
              aria-label={name ? t("composer.folder.change", { folder: name }) : undefined}
              aria-haspopup={menu ? undefined : "dialog"}
              className={stylex.props(styles.trigger, vocab.min, !name && styles.choose).className}
              variant="ghost"
              size="sm"
            >
              <Icon name="folder" size="sm" className={stylex.props(vocab.hold).className} />
              {name ? <PathLabel suffix={name} /> : <span>{t("composer.folder.choose")}</span>}
              {menu && <MenuMark />}
            </Button>
          )}
        </FolderPicker>
      ) : (
        name && (
          <Fact icon="folder" label={t("session.environment.directory")} title={folder?.path}>
            {name}
          </Fact>
        )
      )}
      {projectId && <ProjectChoice place={place} projectId={projectId} />}
      {checkout && (
        <Fact icon="git-branch" label={t(checkoutLabel)}>
          {checkout.branch ?? `${t("session.environment.detached")} ${checkout.head ?? ""}`}
        </Fact>
      )}
      {elsewhere && (
        <Fact icon="server" label={t("connection.location.label")}>
          <RuntimeLocation endpoint={connection.endpoint} onThisComputer={false} />
        </Fact>
      )}
    </div>
  );
}

function MenuMark() {
  return (
    <Icon
      name="chevron-down"
      size="xs"
      className={stylex.props(vocab.hold, vocab.muted).className}
    />
  );
}

function ProjectChoice({ place, projectId }: { place: StartingPlace; projectId: string }) {
  const t = useT();
  const agent = useAgent();
  const projects = useProjects();
  const project = projects.data?.find(({ id }) => id === projectId);
  const name = project?.name ?? t(projects.isPending ? "common.loading" : "projects.unknown");
  if (place.fixed)
    return (
      <Fact icon="blocks" label={t("projects.home.title")}>
        {name}
      </Fact>
    );
  const moveTo = (next?: string) =>
    agent.startDraft({ place: { folder: place.folder, projectId: next } });
  return (
    <PlaceMenu
      label={t("projects.home.title")}
      icon="blocks"
      placement="top start"
      trigger={
        <Button
          aria-label={t("composer.project.change", { project: name })}
          className={stylex.props(styles.trigger, vocab.min).className}
          variant="ghost"
          size="sm"
        >
          <Icon name="blocks" size="sm" className={stylex.props(vocab.hold).className} />
          <bdi {...stylex.props(vocab.truncate)}>{name}</bdi>
          <MenuMark />
        </Button>
      }
      options={projects.data
        ?.filter(({ id, archived }) => !archived || id === projectId)
        .map(({ id, name }) => ({
          id,
          name,
          label: <bdi {...stylex.props(vocab.truncate)}>{name}</bdi>,
        }))}
      selected={projectId}
      onSelect={moveTo}
      action={{ icon: "x", label: t("composer.project.none"), run: () => moveTo() }}
    />
  );
}
