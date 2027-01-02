import { createMessageSave } from "@/app/messageSave";
import { installMarkdownCopy } from "@/features/chat/message/ui/markdown/markdownSelectionCopy";
import { createGoals } from "@/features/goal/application/goals";
import { GoalProvider } from "@/features/goal/public/goals";
import { createTheme } from "@/features/theme/adapters/theme";
import { ThemeProvider } from "@/features/theme/public/theme";
import { createNotifications } from "@/features/notifications/adapters/notifications";
import { NotificationProvider } from "@/features/notifications/public/notifier";
import { createInstalledPlugins } from "@/features/plugins/installedPlugins";
import { InstalledPluginsProvider } from "@/features/plugins/application/installedPluginsContext";
import { PRODUCT_NAME } from "@/app/product";
import { createAgent } from "@/features/agent/adapters/agent";
import { createComposer } from "@/features/composer/adapters/composerStatePorts";
import { ComposerProvider } from "@/features/composer/public/composer";
import { createWorkspace } from "@/features/workspace/adapters/workspace";
import { awaitReloadFocus } from "@/features/workspace/public/viewReloadFocus";
import { WorkspaceProvider } from "@/features/workspace/public/workspace";
import { createWorkingDirectoryPicker } from "@/features/navigation/adapters/workingDirectorySelection";
import { WorkingDirectoryProvider } from "@/features/navigation/public/workingDirectory";
import { createProjects } from "@/features/projects/index";
import { ProjectsProvider } from "@/features/projects/public/projects";
import { createShells } from "@/features/shells/index";
import { ShellsProvider } from "@/features/shells/public/shells";
import { MessageSaveContext } from "@/features/chat/public/messageSave";
import { createAppNavigation } from "./router";
import { createRuntimeMutationJournalStorage } from "@/features/connection/adapters/runtimeMutationJournalStorage";
import { RuntimeProvider } from "@/features/connection/public/runtime";
import "@flame/ui/styles.css";
import { createRoot } from "react-dom/client";
import type { ReactNode } from "react";
import { ApplicationSurface } from "@/app/ApplicationSurface";
import App from "./App";
import { createRuntimeConnection } from "@/features/connection/adapters/runtimeConnection";
import { createBuiltinPlugins } from "@/app/builtinPlugins";
import { createClientHost } from "@/platform/clientHost";
import { installExternalLinks } from "@/platform/externalLinks";
import { followLanguage, prepareLanguage, t } from "@/lib/i18n/index";
import { WindowNotifications } from "@/features/notifications/toaster/window";
import type { NotificationFeed } from "@/features/notifications/public/notifications";
import { ClientRenderer } from "@/app/renderer";
import {
  bindClientPageLifecycle,
  bindDraftExitWarning,
  bindUnseenReload,
  prepareWindowExit,
} from "@/app/pageLifecycle";
import { FAILURE_SCOPE, RootBoundary, StartupFailure } from "@/app/Startup";
import { startupMessages } from "@/app/browserStartup";
import { createStartupScreen } from "@/app/startupScreen";
import { applyWindowChrome, watchWindowChrome } from "@/app/windowChrome";
import { disposeOnHmr } from "@/lib/hmr";
import { StartupProvider } from "@/lib/startup";

const root = createRoot(document.getElementById("root")!);

function startClient(messages: NotificationFeed, render: (content: ReactNode) => void): () => void {
  let rootAttached = true;
  function unmountRoot() {
    if (!rootAttached) return;
    rootAttached = false;
    root.unmount();
  }
  const host = createClientHost();
  const startup = createStartupScreen(document);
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

  const connection = createRuntimeConnection(host, createRuntimeMutationJournalStorage());

  const navigation = createAppNavigation();

  const agent = createAgent(
    connection.client,
    navigation.navigator,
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
      conversationKey: agent.access.conversationKey,
    },
    connection.stream,
  );
  const workspace = createWorkspace(
    navigation.navigator,
    host,
    connection.access.localWorkspaceAvailable,
  );
  const projects = createProjects(connection.client, workspace.access);
  const shells = createShells(connection.client);
  const directory = createWorkingDirectoryPicker(
    () => host.chooseWorkingDirectory(),
    connection.access.localWorkspaceAvailable,
    connection.access.endpoint.currentRuntimeEndpoint,
    connection.client,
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
          onCopyReceipt={({ status, label }) =>
            messages.show(
              status === "copied"
                ? { level: "success", message: t("common.copied") }
                : { level: "error", message: t("common.copyFailed"), description: label },
            )
          }
        >
          {children}
        </ApplicationSurface>
      </ApplicationContext>
    ),
  );
  const plugins = createBuiltinPlugins({
    connection,
    navigation: navigation.navigator,
    agent,
    composer,
    workspace,
    directory,
    projects: projects.access,
    notifications,
    installedPlugins,
    theme,
    goals,
    messages,
    host,
  });

  const messageSave = createMessageSave(connection.client, connection.scope, host.saveFile);
  function ApplicationContext({ children }: { children: ReactNode }) {
    return (
      <StartupProvider value={startup}>
        <GoalProvider value={goals.access}>
          <ThemeProvider value={theme.access}>
            <RuntimeProvider value={connection.access}>
              <agent.Provider>
                <ComposerProvider value={composer.access}>
                  <WorkspaceProvider value={workspace.access}>
                    <WorkingDirectoryProvider value={directory.access}>
                      <ProjectsProvider value={projects.access}>
                        <ShellsProvider value={shells}>
                          <MessageSaveContext value={messageSave}>
                            <NotificationProvider value={notifications.access}>
                              <InstalledPluginsProvider value={installedPlugins.access}>
                                {children}
                              </InstalledPluginsProvider>
                            </NotificationProvider>
                          </MessageSaveContext>
                        </ShellsProvider>
                      </ProjectsProvider>
                    </WorkingDirectoryProvider>
                  </WorkspaceProvider>
                </ComposerProvider>
              </agent.Provider>
            </RuntimeProvider>
          </ThemeProvider>
        </GoalProvider>
      </StartupProvider>
    );
  }

  let unbindExit: (() => void) | undefined;
  const renderer = new ClientRenderer({
    async initializeClientHost() {
      // The system may ask whether this app can read the folder of the local Runtime.
      const explained =
        host.kind === "desktop"
          ? startup.explain(startupMessages().copy["startup.desktop"])
          : undefined;
      await connection.initialize();
      explained?.();
      unbindExit = await host.guardWindowExit?.((proceed) =>
        prepareWindowExit(
          proceed,
          composer.hasUnconfirmedDrafts,
          installedPlugins.prepareWindowExit,
          messages,
        ),
      );
    },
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
      // Start sealing the document before any asynchronous app cleanup can stall.
      const retiring = installedPlugins.dispose().catch((error: unknown) => {
        failures.push(error);
      });
      for (const dispose of [
        () => messages.dispose(),
        disposeExternalLinks,
        disposeMarkdownCopy,
        goals.dispose,
        notifications.dispose,
        composer.dispose,
        directory.cancel,
        workspace.dispose,
        agent.dispose,
        navigation.dispose,
        theme.dispose,
      ]) {
        try {
          await dispose();
        } catch (error) {
          failures.push(error);
        }
      }
      await retiring;
      if (failures.length) throw new AggregateError(failures, "Client owner disposal failed");
      // The control channel must remain usable while any original plugin exit or
      // acknowledgement is unconfirmed. A later controlled reload retries it.
      await connection.dispose();
    },
    reportFailure(scope, error) {
      console.error(`[desktop] ${scope} failed:`, error);
    },
  });

  function teardown() {
    void renderer.dispose().catch((error: unknown) => {
      console.error("[desktop] teardown failed:", error);
    });
  }

  const unbindPageLifecycle = bindClientPageLifecycle(
    window,
    () => {
      installedPlugins.leave();
      teardown();
    },
    () => {
      void connection.access.status.refresh().catch((error: unknown) => {
        console.error("[desktop] runtime refresh failed:", error);
      });
    },
  );
  const stopDraftWarning = bindDraftExitWarning(window, composer);
  const { endpoint } = connection.access;
  const stopUnseenReload = bindUnseenReload(
    window,
    installedPlugins,
    // A token someone typed lives only in this document.
    () =>
      (endpoint.usesDefaultRuntimeConnection() || !endpoint.hasRuntimeAccessToken()) &&
      !composer.hasUnconfirmedDrafts(),
  );

  void renderer.start().catch((error: unknown) => {
    console.error("[desktop] startup failed:", error);
  });

  return () => {
    rootAttached = false;
    unbindExit?.();
    stopDraftWarning();
    stopUnseenReload();
    unbindPageLifecycle();
    teardown();
  };
}

awaitReloadFocus(window);
const forgetLanguage = followLanguage(document);
await prepareLanguage().catch((error: unknown) => {
  console.error("[desktop] built-in language unavailable:", error);
});

root.render(
  <RootBoundary reload={async () => window.location.reload()}>
    <WindowNotifications start={startClient} />
  </RootBoundary>,
);
disposeOnHmr(() => {
  forgetLanguage();
  root.unmount();
});
