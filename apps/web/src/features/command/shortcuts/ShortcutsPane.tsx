import { useMemo } from "react";
import { ShortcutList, type ShortcutItem } from "@flame/ui";
import { useT, labelText, type MessageKey } from "@/lib/i18n/index";
import { SHORTCUT } from "@/features/command/public/commands";
import {
  useEffectiveCommands,
  useShortcutOverrides,
} from "@/features/command/public/shortcutOverrides";
import { COMPOSER_KEY_BINDING } from "@/features/composer/public/extensionPoints";
import { useExtensionPoint } from "@/extensions/selectors/extensions";

export function ShortcutsPane() {
  const t = useT();
  const commands = useEffectiveCommands();
  const fixed = useExtensionPoint(SHORTCUT);
  const composerBindings = useExtensionPoint(COMPOSER_KEY_BINDING);
  const overrides = useShortcutOverrides((state) => state.overrides);
  const editShortcut = useShortcutOverrides((state) => state.editShortcut);
  const resetAll = useShortcutOverrides((state) => state.resetAll);
  const rows = useMemo<ShortcutItem[]>(
    () =>
      [
        ...commands.map((command) => ({
          id: command.id,
          label: labelText(command.label, t),
          combo: command.combo,
          editable: true as const,
          overridden: Object.hasOwn(overrides, command.id),
        })),
        ...fixed.flatMap((shortcut) =>
          shortcut.description === undefined
            ? []
            : [
                {
                  id: `fixed:${shortcut.key}`,
                  label: labelText(shortcut.description, t),
                  combos: [shortcut.key],
                },
              ],
        ),
      ].sort((a, b) => a.label.localeCompare(b.label)),
    [commands, fixed, overrides, t],
  );

  const composerRows = useMemo(() => {
    const bindings = new Map<MessageKey, string[]>();
    for (const { key, description } of composerBindings) {
      if (!description) continue;
      const combos = bindings.get(description) ?? [];
      combos.push(key);
      bindings.set(description, combos);
    }
    return [...bindings].map(([id, combos]) => ({ id, label: t(id), combos }));
  }, [composerBindings, t]);

  return (
    <ShortcutList
      label={t("settings.pane.shortcuts")}
      groups={[
        { label: t("composer.input.label"), items: composerRows },
        { label: t("shortcuts.app"), items: rows },
      ]}
      search={{
        label: t("shortcuts.filterAria"),
        placeholder: t("shortcuts.filter"),
        clearLabel: t("common.clearSearch"),
      }}
      labels={{
        edit: (action) => t("shortcuts.editAria", { action }),
        or: t("shortcuts.or"),
        empty: t("shortcuts.empty"),
        recording: t("shortcuts.recording"),
        cancel: t("common.cancel"),
        reset: t("shortcuts.reset"),
        resetAll: t("shortcuts.resetAll"),
        replace: t("shortcuts.replace"),
        recordAgain: t("shortcuts.recordAgain"),
      }}
      onResetAll={Object.keys(overrides).length ? resetAll : undefined}
      onEdit={(id, edit, replacement) => {
        const conflict = editShortcut(id, edit, replacement);
        if (!conflict) return;
        const { combo, owner } = conflict;
        return {
          combo,
          message: t("shortcuts.conflict", {
            action: owner.label === undefined ? t("shortcuts.app") : labelText(owner.label, t),
          }),
          replaceId: owner.kind === "command" ? owner.commandId : undefined,
        };
      }}
    />
  );
}
