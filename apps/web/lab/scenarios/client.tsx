import { type NotificationFeed } from "@/features/notifications/public/notifications";
import { createImageExport } from "@/platform/imageExport";
import { createGoals } from "@/features/goal/application/goals";
import { GoalProvider } from "@/features/goal/public/goals";
import { ApplicationCalloutLabels } from "@/app/calloutLabels";
import { IMAGE_FILENAME_STEM } from "@/app/product";
import { type ReactNode } from "react";
import { type FlameClient } from "@flame/runtime-client";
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
import { ImageSaveProvider } from "@/features/chat/public/imageSave";
import { createNotifications } from "@/features/notifications/adapters/notifications";
import { NotificationProvider } from "@/features/notifications/public/notifier";
import { createInstalledPlugins } from "@/features/plugins/adapters/installedPlugins";
import { InstalledPluginsProvider } from "@/features/plugins/context";
import { createTheme } from "@/features/theme/adapters/theme";
import { ThemeProvider } from "@/features/theme/public/theme";
import { VISUAL_RUNTIME_ENDPOINT, VISUAL_RUNTIME_GENERATION } from "./agentFixtureFacts";
import { type RuntimeServerScope } from "@/features/connection/public/services";

/** One browser fixture owns these feature instances; production has no default instance. */
export function createVisualClient(runtimeClient: () => FlameClient, messages: NotificationFeed) {
  const host = createBrowserHost();
  const theme = createTheme(document, window);
  const navigation = createMemoryNavigator();
  const projection = createRuntimeConnectionProjection();
  projection.store.setState({
    connectionGeneration: VISUAL_RUNTIME_GENERATION,
    storeNamespace: VISUAL_RUNTIME_GENERATION.storeNamespace,
  });
  const replacements = new Set<() => void>();
  const scope: RuntimeServerScope = {
    followStore(onStore) {
      onStore(VISUAL_RUNTIME_GENERATION.storeNamespace, null);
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
  const stream = {
    connectionGeneration: () => projection.store.getState().connectionGeneration,
    subscribeConnection: (listener: () => void) => projection.store.subscribe(listener),
    reportConnectionLoss: () => undefined,
  };
  const runtime: RuntimeAccess = {
    capabilities: projection.capabilities,
    status: projection.status,
    connection: stream,
    localWorkspaceAvailable: () => false,
    endpoint: createRuntimeEndpoint({
      read: () => configuration.read(),
      defaultTarget: () => configuration.defaultTarget(),
      usesHostCredential: () => configuration.usesHostCredential(),
      reset: () => {
        const changed = configuration.reset();
        if (changed) for (const listener of replacements) listener();
        return changed;
      },
      replace: (next) => {
        const changed = configuration.replace(next);
        if (changed) for (const listener of replacements) listener();
        return changed;
      },
    }),
  };
  const agent = composeAgent(runtimeClient, navigation, runtime, stream, scope, messages);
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
    },
    stream,
  );
  const workspace = createWorkspace(navigation, host, runtime.localWorkspaceAvailable);
  const projects = createProjects(runtimeClient, workspace.access);
  workspace.dock.activate(VISUAL_RUNTIME_GENERATION.storeNamespace);
  const directory = createWorkingDirectoryPicker(
    async () => "/Users/visual/selected-project",
    () => true,
    runtime.endpoint.currentRuntimeEndpoint,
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
  function Wrapper({ children }: { children: ReactNode }) {
    return (
      <GoalProvider value={goals.access}>
        <ApplicationCalloutLabels>
          <ThemeProvider value={theme.access}>
            <RuntimeProvider value={runtime}>
              <agent.Provider>
                <ComposerProvider value={composer.access}>
                  <WorkspaceProvider value={workspace.access}>
                    <WorkingDirectoryProvider value={directory.access}>
                      <ProjectsProvider value={projects.access}>
                        <ImageSaveProvider
                          saveImage={createImageExport(IMAGE_FILENAME_STEM, host.saveFile)}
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
    async dispose() {
      goals.dispose();
      notifications.dispose();
      composer.dispose();
      directory.dispose();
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
