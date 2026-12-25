import * as stylex from "@stylexjs/stylex";
import { motion } from "motion/react";
import { useState, type FormEvent, type ReactNode } from "react";
import { isLoopbackEndpoint } from "@flame/runtime-client";
import { Button, CopyButton, FormField, Input, vocab } from "@flame/ui";
import { WELL_SURFACE } from "@flame/ui/well-surface";
import { color, face, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";
import {
  endpointRejectionText,
  type RuntimeEndpointRejection,
} from "@/features/connection/public/endpoint";
import { useRuntime } from "@/features/connection/public/runtime";
import { runtimeAddressLabel } from "@/features/connection/public/runtimeLocation";
import { useRuntimeServiceStatus } from "@/features/connection/public/serviceStatus";
import { CONNECTION_PANE } from "@/features/settings/public/paneIDs";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { OpeningPage, openingStyles } from "./OpeningPage";

const START_COMMAND = "./flame-runtime";
const TOKEN_COMMAND = "cat ~/.flame/runtime/local-token";

const styles = stylex.create({
  guide: {
    display: "flex",
    flexDirection: "column",
    alignItems: "stretch",
    gap: space.s4,
    width: "min(24rem, 100%)",
  },
  body: {
    margin: 0,
    textAlign: "center",
    textWrap: "balance",
    lineHeight: leading.body,
    color: color.muted,
  },
  command: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    minWidth: 0,
    gap: space.s2,
    paddingBlock: space.s1,
    paddingInlineEnd: space.s1,
  },
  commandText: { minWidth: 0, overflowX: "auto", whiteSpace: "pre", color: color.foreground },
  form: { display: "flex", alignItems: "flex-start", gap: space.s2 },
  token: { flex: 1, minWidth: 0 },
  settings: { "--button-fg": color.muted, alignSelf: "center" },
});

function Command({ children }: { children: string }) {
  const t = useT();
  return (
    <div {...stylex.props(WELL_SURFACE.face, typeStep.code, styles.command)}>
      <code dir="ltr" {...stylex.props(styles.commandText)}>
        {children}
      </code>
      <CopyButton material={children} label={t("common.copy")} copiedLabel={t("common.copied")} />
    </div>
  );
}

function TokenForm({ rejected, pending }: { rejected: boolean; pending: boolean }) {
  const t = useT();
  const { endpoint } = useRuntime();
  const [token, setToken] = useState("");
  const [rejection, setRejection] = useState<RuntimeEndpointRejection>();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (pending || !token.trim()) return;
    const change = endpoint.applyRuntimeEndpoint(endpoint.currentRuntimeEndpoint(), token);
    setRejection(change.kind === "rejected" ? change.reason : undefined);
  };
  const error = rejection
    ? endpointRejectionText(rejection, t)
    : rejected && !pending
      ? t("runtime.connection.tokenRejected")
      : undefined;
  return (
    <form method="post" {...stylex.props(styles.form)} onSubmit={submit}>
      <div {...stylex.props(styles.token)}>
        <FormField error={error}>
          <Input
            autoFocus
            type="password"
            autoComplete="off"
            aria-label={t("settings.connection.token")}
            placeholder={t("settings.connection.token")}
            spellCheck={false}
            value={token}
            onChange={(event) => {
              setToken(event.currentTarget.value);
              setRejection(undefined);
            }}
          />
        </FormField>
      </div>
      <Button
        type="submit"
        variant="primary"
        disabled={!token.trim()}
        focusableWhenDisabled
        isPending={pending}
        {...stylex.props(vocab.hold)}
      >
        {t("runtime.connection.token.connect")}
      </Button>
    </form>
  );
}

/** Stands in for the conversation until the window has reached a Runtime for the first time. */
export function ConnectionPage() {
  const t = useT();
  const workspace = useWorkspace();
  const { endpoint } = useRuntime();
  const service = useRuntimeServiceStatus();
  const { placementTransition } = useMotion();
  const pending = service.phase === "checking";
  // An attempt someone started leaves the page as it is until its answer is in.
  const [failure, setFailure] = useState(service.failure);
  if (!pending && failure !== service.failure) setFailure(service.failure);

  const current = endpoint.currentRuntimeEndpoint();
  const onThisComputer = isLoopbackEndpoint(current);
  const address = <bdi dir="ltr">{runtimeAddressLabel(current)}</bdi>;
  const settings = (
    <Button
      size="sm"
      variant="ghost"
      onClick={(event) =>
        openWorkspaceSettingsPane(workspace, CONNECTION_PANE, event.currentTarget)
      }
      {...stylex.props(styles.settings)}
    >
      {t("runtime.connection.settings")}
    </Button>
  );
  const page = (title: string, body: ReactNode, action?: ReactNode) => (
    <OpeningPage title={title}>
      <div {...stylex.props(styles.guide)}>
        <p {...stylex.props(styles.body, typeStep.uiMd)}>{body}</p>
        {action}
        {settings}
      </div>
    </OpeningPage>
  );
  const describe = () => {
    switch (failure?.reason) {
      case undefined:
        return <OpeningPage title={t("runtime.connection.connecting")} />;
      case "unauthenticated":
        return page(
          t("runtime.connection.token.title"),
          onThisComputer ? t("runtime.connection.token.body") : address,
          <>
            {onThisComputer && <Command>{TOKEN_COMMAND}</Command>}
            <TokenForm rejected={endpoint.hasRuntimeAccessToken()} pending={pending} />
          </>,
        );
      case "incompatible":
        return page(
          t("runtime.connection.incompatible"),
          t("runtime.connection.incompatible.body"),
        );
      default:
        return onThisComputer
          ? page(
              t("runtime.connection.start.title"),
              t("runtime.connection.start.body"),
              <Command>{START_COMMAND}</Command>,
            )
          : page(
              t("runtime.connection.unreachable.title", {
                address: runtimeAddressLabel(current),
              }),
              t("runtime.connection.unreachable.body"),
            );
    }
  };
  return (
    <motion.section
      aria-live="polite"
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      transition={placementTransition}
      data-slot="connection-page"
      {...stylex.props(openingStyles.stage, face.text)}
    >
      {describe()}
    </motion.section>
  );
}
