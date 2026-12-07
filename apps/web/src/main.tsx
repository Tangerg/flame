import { createImageExport } from "@/platform/imageExport";
import { installMarkdownCopy } from "@/features/chat/message/ui/markdown/markdownSelectionCopy";
import { createGoals } from "@/features/goal/application/goals";
import { GoalProvider } from "@/features/goal/public/goals";
import { ApplicationCalloutLabels } from "@/app/calloutLabels";
import { createTheme } from "@/features/theme/adapters/theme";
import { ThemeProvider } from "@/features/theme/public/theme";
import { createNotifications } from "@/features/notifications/adapters/notifications";
import { NotificationProvider } from "@/features/notifications/public/notifier";
import { createInstalledPlugins } from "@/features/plugins/adapters/installedPlugins";
import { InstalledPluginsProvider } from "@/features/plugins/context";
import { IMAGE_FILENAME_STEM, PRODUCT_NAME } from "@/app/product";
import { createAgent } from "@/features/agent/adapters/agent";
import { createComposer } from "@/features/composer/adapters/composerStatePorts";
import { ComposerProvider } from "@/features/composer/public/composer";
import { createWorkspace } from "@/features/workspace/adapters/workspace";
import { WorkspaceProvider } from "@/features/workspace/public/workspace";
import { createWorkingDirectoryPicker } from "@/features/navigation/adapters/workingDirectorySelection";
import { WorkingDirectoryProvider } from "@/features/navigation/public/workingDirectory";
import { createProjects } from "@/features/projects/index";
import { ProjectsProvider } from "@/features/projects/public/projects";
import { ImageSaveProvider } from "@/features/chat/public/imageSave";
import { createAppNavigation } from "@/router";
import { createRuntimeMutationJournalStorage } from "@/features/connection/adapters/runtimeMutationJournalStorage";
import { RuntimeProvider } from "@/features/connection/public/runtime";
import { runtimeRequestMeta } from "@/app/runtimeProtocol";
import "@flame/ui/styles.css";
import { createRoot } from "react-dom/client";
import { type ReactNode } from "react";
import { ApplicationSurface } from "@/app/ApplicationSurface";
import App from "@/App";
import { createRuntimeConnection } from "@/features/connection/adapters/runtimeConnection";
import { createBuiltinPlugins } from "@/app/builtinPlugins";
import { createClientHost } from "@/platform/clientHost";
import { installExternalLinks } from "@/platform/externalLinks";
import { t } from "@/lib/i18n/index";
import { WindowNotifications } from "@/features/notifications/toaster/window";
import { type NotificationFeed } from "@/features/notifications/public/notifications";
import { ClientRenderer } from "@/app/renderer";
import { bindClientPageLifecycle, bindDraftExitWarning } from "@/app/pageLifecycle";
import { FAILURE_SCOPE, RootBoundary, StartupFailure } from "@/app/StartupFailure";
import { applyWindowChrome, watchWindowChrome } from "@/app/windowChrome";
import { disposeOnHmr } from "@/lib/hmr";
import "@/styles/markdown.css";
import "@/styles/overlays.css";

const root = createRoot(document.getElementById("root")!);

function startClient(messages: NotificationFeed, render: (content: ReactNode) => void): () => void {
  let rootAttached = true;
  const unmountRoot = () => {
    if (!rootAttached) return;
    rootAttached = false;
    root.unmount();
  };
  const host = createClientHost();
  const disposeExternalLinks = installExternalLinks(document, host.kind, (error, url) => {
    console.error("[desktop] external link open failed:", error);
    messages.show({
      level: "error",
      message: t("link.openFailed"),
      description: url,
      lifetime: "persistent",
    });
  });
  const disposeMarkdownCopy = installMarkdownCopy(document);
  const theme = createTheme(document, window);

  const connection = createRuntimeConnection(
    host,
    runtimeRequestMeta,
    createRuntimeMutationJournalStorage(),
  );

  const navigation = createAppNavigation();
  const disposeViewLinks = host
    .onViewLink?.(({ view, target, source }) =>
      navigation.navigator.go({
        session: "",
        view,
        target,
        source: source ?? null,
        dock: null,
        settings: null,
        subagent: null,
      }),
    )
    .catch((error: unknown) =>
      console.error("[desktop] could not subscribe to view links:", error),
    );

  const agent = createAgent(
    connection.client,
    navigation.navigator,
    connection.access,
    connection.stream,
    connection.scope,
    messages,
  );
  const goals = createGoals();
  const composer = createComposer(
    {
      getLifecycleSnapshot: agent.access.getAgentSessionLifecycleSnapshot,
      subscribeLifecycle: agent.access.subscribeAgentSessionLifecycle,
      subscribeDeleted: agent.access.subscribeDeletedAgentSession,
    },
    connection.stream,
  );
  const workspace = createWorkspace(
    navigation.navigator,
    host,
    connection.localWorkspaceAvailable,
  );
  const projects = createProjects(connection.client, workspace.access);
  const directory = createWorkingDirectoryPicker(
    () => host.chooseWorkingDirectory(),
    connection.localWorkspaceAvailable,
    connection.access.endpoint.currentRuntimeEndpoint,
  );
  const notifications = createNotifications(
    host,
    agent.access,
    PRODUCT_NAME,
    connection.access.endpoint.currentRuntimeEndpoint,
    messages,
  );
  const installedPlugins = createInstalledPlugins(
    connection,
    workspace.access,
    theme.access,
    (request) => host.saveFile(request),
    (children) => (
      <ApplicationContext>
        <ApplicationSurface
          onCopyReceipt={(receipt) =>
            messages.show({
              level: receipt.status === "copied" ? "success" : "error",
              message: receipt.status === "copied" ? t("common.copied") : t("common.copyFailed"),
              description: receipt.label,
            })
          }
        >
          {children}
        </ApplicationSurface>
      </ApplicationContext>
    ),
  );
  const plugins = createBuiltinPlugins(
    connection,
    navigation.navigator,
    agent,
    composer,
    workspace,
    directory,
    projects.access,
    notifications,
    installedPlugins,
    theme,
    goals,
    messages,
  );

  function ApplicationContext({ children }: { children: ReactNode }) {
    return (
      <GoalProvider value={goals.access}>
        <ApplicationCalloutLabels>
          <ThemeProvider value={theme.access}>
            <RuntimeProvider value={connection.access}>
              <agent.Provider>
                <ComposerProvider value={composer.access}>
                  <WorkspaceProvider value={workspace.access}>
                    <WorkingDirectoryProvider value={directory.access}>
                      <ProjectsProvider value={projects.access}>
                        <ImageSaveProvider
                          saveImage={(source) =>
                            createImageExport(IMAGE_FILENAME_STEM, host.saveFile)(source)
                          }
                        >
                          <NotificationProvider value={notifications.access}>
                            <InstalledPluginsProvider value={installedPlugins.access}>
                              {children}
                            </InstalledPluginsProvider>
                          </NotificationProvider>
                        </ImageSaveProvider>
                      </ProjectsProvider>
                    </WorkingDirectoryProvider>
                  </WorkspaceProvider>
                </ComposerProvider>
              </agent.Provider>
            </RuntimeProvider>
          </ThemeProvider>
        </ApplicationCalloutLabels>
      </GoalProvider>
    );
  }

  const renderer = new ClientRenderer({
    initializeClientHost: connection.initialize,
    prepareWindowChrome: () => applyWindowChrome(host),
    watchWindowChrome: () => watchWindowChrome(host),
    mount() {
      render(
        <RootBoundary reload={installedPlugins.reload}>
          <ApplicationContext>
            <App plugins={plugins} navigation={navigation} />
          </ApplicationContext>
        </RootBoundary>,
      );
      return { unmount: unmountRoot };
    },
    mountStartupFailure(error) {
      render(
        <StartupFailure
          scope={FAILURE_SCOPE.startup}
          error={error}
          reload={installedPlugins.reload}
        />,
      );
      return { unmount: unmountRoot };
    },
    closeConnection: async () => {
      const failures: unknown[] = [];
      for (const dispose of [
        () => messages.dispose(),
        disposeExternalLinks,
        disposeMarkdownCopy,
        async () => (await disposeViewLinks)?.(),
        goals.dispose,
        notifications.dispose,
        composer.dispose,
        directory.dispose,
        workspace.dispose,
        agent.dispose,
        navigation.dispose,
        installedPlugins.dispose,
        theme.dispose,
      ]) {
        try {
          await dispose();
        } catch (error) {
          failures.push(error);
        }
      }
      if (failures.length) throw new AggregateError(failures, "Client owner disposal failed");
      // The control channel must remain usable while any original plugin exit or
      // acknowledgement is unconfirmed. A later controlled reload retries it.
      await connection.dispose();
    },
    reportFailure(scope, error) {
      console.error(`[desktop] ${scope} failed:`, error);
    },
  });

  const teardown = () => {
    void renderer.dispose().catch((error: unknown) => {
      console.error("[desktop] teardown failed:", error);
    });
  };

  const unbindPageLifecycle = bindClientPageLifecycle(window, teardown, () => {
    void connection.access.status.refresh().catch((error: unknown) => {
      console.error("[desktop] runtime refresh failed:", error);
    });
  });
  const stopDraftWarning = bindDraftExitWarning(window, composer);

  void renderer.start().catch((error: unknown) => {
    console.error("[desktop] startup failed:", error);
  });

  return () => {
    rootAttached = false;
    stopDraftWarning();
    unbindPageLifecycle();
    teardown();
  };
}

root.render(
  <RootBoundary reload={async () => window.location.reload()}>
    <WindowNotifications start={startClient} />
  </RootBoundary>,
);
disposeOnHmr(() => root.unmount());
