import type { NotificationFeed } from "@/features/notifications/public/notifications";
import { createMessageSave } from "@/app/messageSave";
import { createGoals } from "@/features/goal/application/goals";
import { GoalProvider } from "@/features/goal/public/goals";
import type { ReactNode } from "react";
import type { FlameClient } from "@flame/runtime-client";
import { createMemoryNavigator } from "@/test/memoryNavigator";
import { createBrowserHost } from "@/platform/browserHost";
import { createRuntimeConnectionProjection } from "@/features/connection/adapters/runtimeConnectionProjection";
import {
  createRuntimeEndpoint,
  type RuntimeEndpointConfiguration,
} from "@/features/connection/application/runtimeEndpoint";
import { RuntimeProvider, type RuntimeAccess } from "@/features/connection/public/runtime";
import { composeAgent } from "@/features/agent/adapters/agent";
import { createComposer } from "@/features/composer/adapters/composerStatePorts";
import { ComposerProvider } from "@/features/composer/public/composer";
import { createWorkspace } from "@/features/workspace/adapters/workspace";
import { WorkspaceProvider } from "@/features/workspace/public/workspace";
import { createWorkingDirectoryPicker } from "@/features/navigation/adapters/workingDirectorySelection";
import { WorkingDirectoryProvider } from "@/features/navigation/public/workingDirectory";
import { createProjects } from "@/features/projects";
import { ProjectsProvider } from "@/features/projects/public/projects";
import { createShells } from "@/features/shells/index";
import { ShellsProvider } from "@/features/shells/public/shells";
import { MessageSaveContext } from "@/features/chat/public/messageSave";
import { createNotifications } from "@/features/notifications/adapters/notifications";
import { NotificationProvider } from "@/features/notifications/public/notifier";
import { createInstalledPlugins } from "@/features/plugins/installedPlugins";
import { InstalledPluginsProvider } from "@/features/plugins/application/installedPluginsContext";
import { createTheme } from "@/features/theme/adapters/theme";
import { ThemeProvider } from "@/features/theme/public/theme";
import { VISUAL_RUNTIME_ENDPOINT, VISUAL_RUNTIME_PROCESS } from "./agentFixtureFacts";
import {
  RuntimeConnectionGeneration,
  type RuntimeServerScope,
  type RuntimeStream,
} from "@/features/connection/public/services";

/** One browser fixture owns these feature instances; production has no default instance. */
export function createVisualClient(runtimeClient: () => FlameClient, messages: NotificationFeed) {
  const host = createBrowserHost();
  const theme = createTheme(document, window);
  const navigation = createMemoryNavigator({}, window.location.href);
  const projection = createRuntimeConnectionProjection();
  const connection = new RuntimeConnectionGeneration(VISUAL_RUNTIME_PROCESS);
  projection.store.setState({
    process: VISUAL_RUNTIME_PROCESS,
    connection,
    observing: connection,
  });
  const replacements = new Set<() => void>();
  const scope: RuntimeServerScope = {
    followStore(onStore) {
      onStore(VISUAL_RUNTIME_PROCESS.storeNamespace, null);
      return () => undefined;
    },
    subscribeReplacement(listener: () => void) {
      replacements.add(listener);
      return () => {
        replacements.delete(listener);
      };
    },
  };
  let configuration: RuntimeEndpointConfiguration = {
    read: () => ({ endpoint: VISUAL_RUNTIME_ENDPOINT }),
    defaultTarget: () => ({ endpoint: VISUAL_RUNTIME_ENDPOINT }),
    usesHostCredential: () => true,
    replace() {
      throw new Error("Visual Runtime endpoint is not bound");
    },
    reset() {
      throw new Error("Visual Runtime endpoint is not bound");
    },
  };
  const endpointListeners = new Set<() => void>();
  const stream: RuntimeStream = {
    process: () => projection.store.getState().process,
    connectionGeneration: () => projection.store.getState().connection,
    catalogGeneration: () => projection.store.getState().connection,
    subscribeConnection: (listener) => projection.store.subscribe(listener),
    openCatalogs: () => undefined,
    reportConnectionLoss: () => undefined,
  };
  const runtime: RuntimeAccess = {
    capabilities: projection.capabilities,
    status: projection.status,
    connection: stream,
    localWorkspaceAvailable: () => false,
    endpoint: createRuntimeEndpoint(
      {
        read: () => configuration.read(),
        defaultTarget: () => configuration.defaultTarget(),
        usesHostCredential: () => configuration.usesHostCredential(),
        reset: () => {
          const changed = configuration.reset();
          if (changed) {
            for (const listener of replacements) {
              listener();
            }
          }
          return changed;
        },
        replace: (next) => {
          const changed = configuration.replace(next);
          if (changed) {
            for (const listener of replacements) {
              listener();
            }
          }
          return changed;
        },
      },
      (listener) => {
        endpointListeners.add(listener);
        return () => endpointListeners.delete(listener);
      },
    ),
  };
  const agent = composeAgent(runtimeClient, navigation, stream, scope, messages);
  agent.dependencies = {
    ...agent.dependencies,
    useObserveActiveSession: () => {},
  };
  agent.start();
  const goals = createGoals();
  const composer = createComposer(
    {
      getLifecycleSnapshot: agent.access.getAgentSessionLifecycleSnapshot,
      subscribeLifecycle: agent.access.subscribeAgentSessionLifecycle,
      subscribeDeleted: agent.access.subscribeDeletedAgentSession,
      conversationKey: agent.access.conversationKey,
    },
    stream,
  );
  const workspace = createWorkspace(navigation, host, runtime.localWorkspaceAvailable);
  const projects = createProjects(runtimeClient, workspace.access);
  const shells = createShells(runtimeClient);
  workspace.dock.activate(VISUAL_RUNTIME_PROCESS.storeNamespace);
  const directory = createWorkingDirectoryPicker(
    async () => "/Users/visual/selected-project",
    () => true,
    runtime.endpoint.currentRuntimeEndpoint,
    runtimeClient,
  );
  const notifications = createNotifications(
    host,
    agent.access,
    "Flame",
    runtime.endpoint.currentRuntimeEndpoint,
    messages,
  );
  const installedPlugins = createInstalledPlugins(
    {
      client: runtimeClient,
      useStoreNamespace: projection.useStoreNamespace,
      openBrowserRealmClient() {
        throw new Error("This visual Runtime does not support browser Realms");
      },
    },
    workspace.access,
    theme.access,
    (request) => host.saveFile(request),
    (children) => <Wrapper>{children}</Wrapper>,
  );
  const messageSave = createMessageSave(runtimeClient, scope, host.saveFile);
  function Wrapper({ children }: { children: ReactNode }) {
    return (
      <GoalProvider value={goals.access}>
        <ThemeProvider value={theme.access}>
          <RuntimeProvider value={runtime}>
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
    );
  }
  return {
    host,
    theme,
    goals,
    navigation,
    projection,
    runtime,
    stream,
    scope,
    agent,
    composer,
    workspace,
    directory,
    projects,
    notifications,
    messages,
    installedPlugins,
    Wrapper,
    bindEndpoint(next: RuntimeEndpointConfiguration) {
      configuration = next;
    },
    endpointChanged() {
      for (const listener of endpointListeners) {
        listener();
      }
    },
    async dispose() {
      goals.dispose();
      notifications.dispose();
      composer.dispose();
      directory.cancel();
      workspace.dispose();
      agent.dispose();
      projection.dispose();
      theme.dispose();
      replacements.clear();
      await installedPlugins.dispose();
    },
  };
}
export type VisualClient = ReturnType<typeof createVisualClient>;
