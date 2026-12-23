import { useWorkspace } from "@/features/workspace/public/workspace";
import { useComposer } from "@/features/composer/public/composer";
import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { useT, labelText, type Label } from "@/lib/i18n/index";
import { Kbd } from "@/ui/index";
import { EmptyState, SearchOverlay } from "@flame/ui";
import { shortcutLabel, useEffectiveCommands } from "@/features/command/public/shortcutOverrides";
import { COMMAND } from "@/features/command/public/commands";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { useActiveSessionId } from "@/features/agent/public/session";
import { offeredViews, useWorkspaceViews } from "@/features/workspace/public/views";
import { WORKSPACE_SETTINGS_VIEW, openWorkspaceView } from "@/features/workspace/public/navigation";
import { matchCommands } from "@/features/command/menu/application/commandMatches";
import { useCommandMenuStore } from "@/features/command/menu/application/commandMenuState";
import {
  COMMAND_MENU_COMMAND,
  WORKBENCH_SEARCH_COMMAND,
} from "@/features/command/public/commandMenu";
import { leading } from "@flame/ui/tokens.stylex";
import { useWorkbenchSearch } from "./useWorkbenchSearch";
const cmd = stylex.create({
  label: {
    minWidth: 0,
    flex: 1,
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
  },
  keys: { flexShrink: 0 },
});

interface CommandChoice {
  key: string;
  label: string;
  combo?: string;
  run: (origin?: HTMLElement) => void;
}

export function CommandMenu() {
  const workspaceAccess = useWorkspace();
  const { captureEditorFocusReturn } = useComposer();

  const t = useT();
  const opening = useCommandMenuStore((state) => state.opening);
  const preparedActions = opening?.preparedActions;
  const setOpen = useCommandMenuStore((state) => state.setOpen);
  const query = useCommandMenuStore((state) => state.query);
  const setQuery = useCommandMenuStore((state) => state.setQuery);
  const commands = useEffectiveCommands();
  const views = offeredViews(useWorkspaceViews(), useActiveSessionId());
  const searchWorkbench = opening?.scope === "workbench";
  const search = useWorkbenchSearch(searchWorkbench, query);

  const viewRow = (id: string, title: Label): CommandChoice => ({
    key: `view:${id}`,
    label: t("commandMenu.view", { title: labelText(title, t) }),
    run: (origin) => openWorkspaceView(workspaceAccess, id, origin),
  });

  const choices: CommandChoice[] = [
    ...commands.flatMap((command) => {
      if (command.id === COMMAND_MENU_COMMAND || command.id === WORKBENCH_SEARCH_COMMAND) return [];
      let run = () => void command.run();
      if (command.prepareForMenu) {
        const registration = lookupExtensionByKey(COMMAND, command.id);
        const action = registration && preparedActions?.get(registration);
        if (!action) return [];
        run = () => {
          if (lookupExtensionByKey(COMMAND, command.id) === registration) void action();
        };
      }
      return [{ key: command.id, label: labelText(command.label, t), combo: command.combo, run }];
    }),
    ...views
      .filter((view) => view.id !== WORKSPACE_SETTINGS_VIEW)
      .map((view) => viewRow(view.id, view.title)),
  ];

  return (
    <SearchOverlay
      open={opening !== null}
      onOpenChange={(open) => setOpen(open, opening?.scope)}
      captureFocusReturn={captureEditorFocusReturn}
      label={t(searchWorkbench ? "workbenchSearch.title" : "command.openCommandMenu")}
      placeholder={t(searchWorkbench ? "workbenchSearch.placeholder" : "commandMenu.placeholder")}
      query={{ value: query, onChange: setQuery }}
      descriptionId={searchWorkbench ? search.descriptionId : undefined}
      notice={searchWorkbench ? search.notice : undefined}
      empty={
        searchWorkbench && (search.pending || search.unavailable) ? null : (
          <EmptyState
            icon={iconGlyph(searchWorkbench ? "search" : "command")}
            size="compact"
            title={t(searchWorkbench ? "workbenchSearch.empty" : "commandMenu.empty.title")}
          />
        )
      }
      options={(term) => {
        const actions = matchCommands(choices, term).map((choice) => ({
          key: choice.key,
          onSelect: choice.run,
          children: (
            <>
              <span {...stylex.props(cmd.label)}>{choice.label}</span>
              {choice.combo && (
                <Kbd variant="inline" {...stylex.props(cmd.keys)}>
                  {shortcutLabel(choice.combo)}
                </Kbd>
              )}
            </>
          ),
        }));
        if (!searchWorkbench) return actions;
        return {
          groups: [
            search.sessions,
            { key: "actions", label: t("workbenchSearch.actions"), items: actions },
            search.files,
          ],
        };
      }}
    />
  );
}
