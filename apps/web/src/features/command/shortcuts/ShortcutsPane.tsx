import { Icon, iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import {
  type RefObject,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { Kbd, TextButton } from "@/ui/index";
import {
  Button,
  EmptyState,
  FilterBar,
  PanelSection,
  PinnedList,
  SearchField,
  TextField,
  useContentVisible,
} from "@flame/ui";
import { useT, labelText, type MessageKey } from "@/lib/i18n/index";
import {
  MODIFIER_ALIASES,
  normalizeHotkey,
  areHotkeysEqual,
  formatForDisplay,
} from "@tanstack/hotkeys";
import { useHotkeyRecorder } from "@tanstack/react-hotkeys";
import { SHORTCUT } from "@/features/command/public/commands";
import {
  useEffectiveCommands,
  useShortcutOverrides,
} from "@/features/command/public/shortcutOverrides";
import { COMPOSER_KEY_BINDING } from "@/features/composer/public/extensionPoints";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { color, layout, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { SettingRow } from "@/ui/settings/SettingRow";
import { SettingsGroup } from "@/ui/settings/SettingsGroup";
const sc = stylex.create({
  rows: { "--setting-row-padding": space.s1 },
  keys: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s1,
  },
  controls: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
  },
  alternative: { display: "inline-flex", alignItems: "center", gap: space.s2 },
  alternativeLead: { color: color.fgMuted },
  change: {
    marginInlineEnd: "calc(-1 * var(--button-inset))",
    whiteSpace: "nowrap",
  },
  recorder: { width: "12em", maxWidth: "100%" },
  warn: { color: color.warning },
});

interface Row {
  id: string;
  label: string;
  combo: string | undefined;
  editable: boolean;
  overridden: boolean;
}

type Recording =
  | { commandId: string; conflict: null }
  | { commandId: string; conflict: { combo: string; with: Row } };

function Keys({ combo, id }: { combo: string; id?: string }) {
  const normalized = normalizeHotkey(combo);
  return (
    <span id={id}>
      <span className="sr-only">{formatForDisplay(normalized, { useSymbols: false })}</span>
      <span aria-hidden="true" {...stylex.props(sc.keys)}>
        {formatForDisplay(normalized, { parts: true }).map((part, index) => (
          <Kbd key={index}>{part}</Kbd>
        ))}
      </span>
    </span>
  );
}

const modifierNames = new Map(
  Object.entries(MODIFIER_ALIASES).map(([name, modifier]) => [
    name.toLowerCase(),
    modifier.toLowerCase(),
  ]),
);

function shortcutSearchText(value: string) {
  const text = value.normalize("NFKC").trim().toLowerCase();
  const parts = text.split(/[+\s]+/u).filter(Boolean);
  // A trailing plus can name the key itself, as in Mod++.
  if (/(?:^|[+\s])\+$/u.test(text)) parts.push("+");
  const key = parts.pop() ?? "";
  const modifiers = parts.map((part) => modifierNames.get(part));
  const prefix = modifiers.every((part) => part !== undefined)
    ? modifiers.sort().join("")
    : parts.join("");
  return prefix + (modifierNames.get(key) ?? key);
}

function conflictingShortcut(rows: readonly Row[], commandId: string, combo: string) {
  const candidate = normalizeHotkey(combo);
  return rows.find(
    (other) =>
      other.id !== commandId &&
      other.combo !== undefined &&
      areHotkeysEqual(normalizeHotkey(other.combo), candidate),
  );
}

function ShortcutRow({
  row,
  rows,
  recording,
  onRecordingChange,
  onReturnFocus,
}: {
  row: Row;
  rows: readonly Row[];
  recording: Recording | null;
  onRecordingChange(recording: Recording | null): void;
  onReturnFocus(trigger: RefObject<HTMLButtonElement | null>): void;
}) {
  const t = useT();
  const change = useRef<HTMLButtonElement>(null);
  const recordingInput = useRef<HTMLInputElement>(null);
  const statusId = useId();
  const keysId = useId();
  const { rebind, reset } = useShortcutOverrides.getState();
  const mine = recording?.commandId === row.id ? recording : null;
  const conflict = mine?.conflict;
  const displayedCombo = conflict?.combo ?? row.combo;
  const locked = recording !== null && mine === null;

  function beginRecording() {
    recordingInput.current?.focus();
    onRecordingChange({ commandId: row.id, conflict: null });
  }

  function closeRecorder(apply?: () => void) {
    onReturnFocus(change);
    apply?.();
    onRecordingChange(null);
  }

  const recorder = useHotkeyRecorder({
    recordBy: "auto",
    ignoreInputs: false,
    onRecord: (combo) => {
      const holder = conflictingShortcut(rows, row.id, combo);
      if (holder) onRecordingChange({ commandId: row.id, conflict: { combo, with: holder } });
      else closeRecorder(() => rebind(row.id, combo));
    },
    onCancel: () => closeRecorder(),
    onClear: () => closeRecorder(() => rebind(row.id, null)),
  });
  const { startRecording, stopRecording } = recorder;
  // Capture ends before reviewing a conflict so Tab and button activation reach its actions.
  const active = mine !== null && !conflict;
  useEffect(() => {
    if (active) startRecording();
    return stopRecording;
  }, [active, startRecording, stopRecording]);

  return (
    <SettingRow
      label={row.label}
      sub={
        conflict ? (
          <span role="alert" id={statusId} {...stylex.props(sc.warn)}>
            {t("shortcuts.conflict", { action: conflict.with.label })}
          </span>
        ) : mine ? (
          <span role="status" id={statusId}>
            {t("shortcuts.recording")}
          </span>
        ) : undefined
      }
    >
      {row.editable ? (
        <div
          role="group"
          aria-label={row.label}
          onKeyDownCapture={(event) => {
            if (!mine || event.key !== "Escape") return;
            event.preventDefault();
            event.stopPropagation();
            closeRecorder();
          }}
          onKeyDown={(event) => {
            if (mine) event.stopPropagation();
          }}
          {...stylex.props(sc.controls)}
        >
          {!mine && row.overridden && (
            <TextButton
              tone="muted"
              size="sm"
              disabled={locked}
              onClick={() => {
                onReturnFocus(change);
                reset(row.id);
              }}
            >
              {t("shortcuts.reset")}
            </TextButton>
          )}
          {!mine && (
            <Button
              ref={change}
              variant="ghost"
              size="sm"
              disabled={locked}
              aria-label={t("shortcuts.editAria", { action: row.label })}
              aria-describedby={row.combo ? keysId : undefined}
              onClick={beginRecording}
              styles={sc.change}
            >
              {row.combo && <Keys combo={row.combo} id={keysId} />}
              <Icon name={row.combo ? "edit" : "plus"} size="sm" />
            </Button>
          )}
          {mine && (
            <TextField
              ref={recordingInput}
              readOnly
              autoFocus
              aria-label={t("shortcuts.editAria", { action: row.label })}
              aria-describedby={statusId}
              value={displayedCombo ? formatForDisplay(normalizeHotkey(displayedCombo)) : ""}
              styles={sc.recorder}
            />
          )}
          {conflict?.with.editable && (
            <TextButton
              tone="accent"
              size="sm"
              onClick={() => {
                const holder = conflictingShortcut(rows, row.id, conflict.combo);
                if (holder && holder.id !== conflict.with.id) {
                  onRecordingChange({
                    commandId: row.id,
                    conflict: { combo: conflict.combo, with: holder },
                  });
                  return;
                }
                closeRecorder(() => rebind(row.id, conflict.combo, holder?.id));
              }}
            >
              {t("shortcuts.replace")}
            </TextButton>
          )}
          {conflict && (
            <TextButton tone="muted" size="sm" onClick={beginRecording}>
              {t("shortcuts.recordAgain")}
            </TextButton>
          )}
          {mine && (
            <TextButton tone="muted" size="sm" onClick={() => closeRecorder()}>
              {t("common.cancel")}
            </TextButton>
          )}
        </div>
      ) : (
        row.combo && <Keys combo={row.combo} />
      )}
    </SettingRow>
  );
}

export function ShortcutsPane() {
  const t = useT();
  const commands = useEffectiveCommands();
  const fixed = useExtensionPoint(SHORTCUT);
  const composerBindings = useExtensionPoint(COMPOSER_KEY_BINDING);
  const overrides = useShortcutOverrides((state) => state.overrides);
  const { resetAll } = useShortcutOverrides.getState();
  const visible = useContentVisible();
  const filter = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [recording, setRecordingFor] = useState<Recording | null>(null);
  const focusReturn = useRef<{ trigger: RefObject<HTMLButtonElement | null> | null } | undefined>(
    undefined,
  );

  useLayoutEffect(() => {
    const request = focusReturn.current;
    focusReturn.current = undefined;
    if (!request) return;
    // The trigger is read after this update mounts it again; the update can also
    // remove its row from combo-filtered results.
    const trigger = request.trigger?.current;
    const target = trigger?.isConnected ? trigger : filter.current;
    if (!target) return;
    target.focus();
    // WebKit may advance focus again when Tab cancels capture and removes the field.
    const doc = target.ownerDocument;
    const frame = requestAnimationFrame(() => {
      if (target.isConnected && doc.activeElement === doc.body) target.focus();
    });
    return () => cancelAnimationFrame(frame);
  });

  const rows = useMemo<Row[]>(
    () =>
      [
        ...commands.map((command) => ({
          id: command.id,
          label: labelText(command.label, t),
          combo: command.combo,
          editable: true,
          overridden: Object.hasOwn(overrides, command.id),
        })),
        ...fixed.flatMap((shortcut) =>
          shortcut.description === undefined
            ? []
            : [
                {
                  id: `fixed:${shortcut.key}`,
                  label: labelText(shortcut.description, t),
                  combo: shortcut.key,
                  editable: false,
                  overridden: false,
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

  const { shown, shownComposer } = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return { shown: rows, shownComposer: composerRows };
    const keys = shortcutSearchText(q);
    const matchesCombo = (combo: string) => {
      const normalized = normalizeHotkey(combo);
      return [
        combo,
        formatForDisplay(normalized),
        formatForDisplay(normalized, { useSymbols: false }),
      ].some((text) => shortcutSearchText(text).includes(keys));
    };
    const matchesLabel = (label: string) => label.toLowerCase().includes(q);
    return {
      shown: rows.filter(
        ({ label, combo }) => matchesLabel(label) || (combo && matchesCombo(combo)),
      ),
      shownComposer: composerRows.filter(
        ({ label, combos }) => matchesLabel(label) || combos.some(matchesCombo),
      ),
    };
  }, [rows, composerRows, query]);

  // An unapplied capture lives only while its recorder is visible and shown; otherwise
  // it would keep suppressing every global shortcut with no Cancel to reach.
  if (recording && !(visible && shown.some((row) => row.id === recording.commandId))) {
    setRecordingFor(null);
  }

  const recordingActive = recording !== null;
  return (
    <PinnedList
      className={stylex.props(sc.rows).className}
      controls={
        <FilterBar
          label={t("settings.pane.shortcuts")}
          search={
            <SearchField
              ref={filter}
              size="lg"
              disabled={recordingActive}
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              onClear={() => setQuery("")}
              clearLabel={t("common.clearSearch")}
              placeholder={t("shortcuts.filter")}
              aria-label={t("shortcuts.filterAria")}
            />
          }
          actions={
            Object.keys(overrides).length > 0 && (
              <Button
                variant="ghost"
                disabled={recordingActive}
                onClick={() => {
                  focusReturn.current = { trigger: null };
                  resetAll();
                }}
              >
                {t("shortcuts.resetAll")}
              </Button>
            )
          }
        />
      }
    >
      {shownComposer.length > 0 && (
        <PanelSection title={t("composer.input.label")}>
          <SettingsGroup>
            {shownComposer.map(({ id, label, combos }) => (
              <SettingRow label={label} key={id}>
                <span {...stylex.props(sc.controls)}>
                  {combos.map((combo, index) => (
                    <span key={combo} {...stylex.props(sc.alternative)}>
                      {index > 0 && (
                        <span {...stylex.props(sc.alternativeLead, typeStep.uiSm)}>
                          {t("shortcuts.or")}
                        </span>
                      )}
                      <Keys combo={combo} />
                    </span>
                  ))}
                </span>
              </SettingRow>
            ))}
          </SettingsGroup>
        </PanelSection>
      )}
      {shown.length > 0 && (
        <PanelSection title={t("shortcuts.app")}>
          <SettingsGroup>
            {shown.map((row) => (
              <ShortcutRow
                key={row.id}
                row={row}
                rows={rows}
                recording={recording}
                onRecordingChange={setRecordingFor}
                onReturnFocus={(trigger) => {
                  focusReturn.current = { trigger };
                }}
              />
            ))}
          </SettingsGroup>
        </PanelSection>
      )}
      {shown.length === 0 && shownComposer.length === 0 && (
        <SettingsGroup>
          <EmptyState icon={iconGlyph("search")} title={t("shortcuts.empty")} />
        </SettingsGroup>
      )}
    </PinnedList>
  );
}
