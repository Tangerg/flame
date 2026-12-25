import { Icon, iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import {
  type ReactNode,
  type RefObject,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  Button,
  EmptyState,
  FilterBar,
  Kbd,
  ListRow,
  PanelSection,
  PinnedList,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  SearchField,
  useContentVisible,
  Input,
} from "@flame/ui";
import { useT, labelText, type MessageKey } from "@/lib/i18n/index";
import { MODIFIER_ALIASES, normalizeHotkey, formatForDisplay } from "@tanstack/hotkeys";
import { useHotkeyRecorder } from "@tanstack/react-hotkeys";
import { SHORTCUT } from "@/features/command/public/commands";
import {
  type ShortcutConflict,
  type ShortcutEdit,
  type ShortcutReplacement,
  shortcutLabel,
  useEffectiveCommands,
  useShortcutOverrides,
} from "@/features/command/public/shortcutOverrides";
import { COMPOSER_KEY_BINDING } from "@/features/composer/public/extensionPoints";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { color, layout, space, type as typeStep } from "@flame/ui/tokens.stylex";
const sc = stylex.create({
  rows: { "--layout-row-padding": space.s1 },
  // Off the baseline, the keycaps leave the button's line at its own height.
  keys: {
    display: "inline-flex",
    alignItems: "center",
    verticalAlign: "top",
    gap: space.s1,
  },
  controls: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
  },
  alternative: { display: "inline-flex", alignItems: "center", gap: space.s2 },
  alternativeLead: { color: color.muted },
  // The last button's text ends where the keycaps of the other rows end.
  last: { marginInlineEnd: "calc(-1 * var(--button-inset))" },
  recorder: { width: "12em", maxWidth: "100%" },
});

interface Row {
  id: string;
  label: string;
  combo: string | undefined;
  editable: boolean;
  overridden: boolean;
}

type Editing =
  | { commandId: string; kind: "recording" }
  | { commandId: string; kind: "conflict"; edit: ShortcutEdit; conflict: ShortcutConflict };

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

function ShortcutRow({
  row,
  editing,
  onEditingChange,
  onReturnFocus,
}: {
  row: Row;
  editing: Editing | null;
  onEditingChange(editing: Editing | null): void;
  onReturnFocus(trigger: RefObject<HTMLButtonElement | null>): void;
}) {
  const t = useT();
  const change = useRef<HTMLButtonElement>(null);
  const restore = useRef<HTMLButtonElement>(null);
  const recordingInput = useRef<HTMLInputElement>(null);
  const statusId = useId();
  const keysId = useId();
  const { editShortcut } = useShortcutOverrides.getState();
  const mine = editing?.commandId === row.id ? editing : null;
  const review = mine?.kind === "conflict" ? mine : undefined;
  const conflict = review?.conflict;
  const owner = conflict?.owner;
  const displayedCombo = conflict?.combo ?? row.combo;
  const locked = editing !== null && mine === null;

  function beginRecording() {
    recordingInput.current?.focus();
    onEditingChange({ commandId: row.id, kind: "recording" });
  }

  function endEditing(trigger = change) {
    onReturnFocus(trigger);
    onEditingChange(null);
  }

  function cancelEditing() {
    endEditing(review?.edit.kind === "restore" ? restore : change);
  }

  function applyEdit(edit: ShortcutEdit, replacement?: ShortcutReplacement) {
    const conflict = editShortcut(row.id, edit, replacement);
    if (conflict) {
      onEditingChange({ commandId: row.id, kind: "conflict", edit, conflict });
    } else {
      endEditing();
    }
  }

  const recorder = useHotkeyRecorder({
    recordBy: "auto",
    ignoreInputs: false,
    onRecord: (combo) => applyEdit({ kind: "assign", combo }),
    onCancel: cancelEditing,
    onClear: () => applyEdit({ kind: "assign", combo: null }),
  });
  const { startRecording, stopRecording } = recorder;
  // Capture ends before reviewing a conflict so Tab and button activation reach its actions.
  const active = mine?.kind === "recording";
  useEffect(() => {
    if (active) startRecording();
    return stopRecording;
  }, [active, startRecording, stopRecording]);

  return (
    <ShortcutLine
      label={row.label}
      status={
        conflict ? (
          <span key="conflict" role="alert" id={statusId}>
            <RecordMeta tone="warning">
              {t("shortcuts.conflict", {
                action: owner?.label === undefined ? t("shortcuts.app") : labelText(owner.label, t),
              })}
            </RecordMeta>
          </span>
        ) : mine ? (
          <span key="recording" role="status" id={statusId}>
            <RecordMeta>{t("shortcuts.recording")}</RecordMeta>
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
            cancelEditing();
          }}
          onKeyDown={(event) => {
            if (mine) event.stopPropagation();
          }}
          {...stylex.props(sc.controls)}
        >
          {!mine && row.overridden && (
            <Button
              ref={restore}
              variant="ghost"
              size="sm"
              disabled={locked}
              onClick={() => applyEdit({ kind: "restore" })}
            >
              {t("shortcuts.reset")}
            </Button>
          )}
          {!mine && (
            <Button
              ref={change}
              disabled={locked}
              aria-label={t("shortcuts.editAria", { action: row.label })}
              aria-describedby={row.combo ? keysId : undefined}
              onClick={beginRecording}
              variant="ghost"
              size="sm"
              {...stylex.props(sc.last)}
            >
              {row.combo && <Keys combo={row.combo} id={keysId} />}
              <Icon name={row.combo ? "edit" : "plus"} size="sm" />
            </Button>
          )}
          {mine && (
            <Input
              ref={recordingInput}
              autoFocus
              aria-label={t("shortcuts.editAria", { action: row.label })}
              aria-describedby={statusId}
              value={displayedCombo ? shortcutLabel(displayedCombo) : ""}
              readOnly
              {...stylex.props(sc.recorder)}
            />
          )}
          {review && owner?.kind === "command" && (
            <Button
              variant="primary"
              size="sm"
              onClick={() =>
                applyEdit(review.edit, { commandId: owner.commandId, combo: review.conflict.combo })
              }
            >
              {t("shortcuts.replace")}
            </Button>
          )}
          {review?.edit.kind === "assign" && (
            <Button variant="ghost" size="sm" onClick={beginRecording}>
              {t("shortcuts.recordAgain")}
            </Button>
          )}
          {mine && (
            <Button variant="ghost" size="sm" onClick={cancelEditing} {...stylex.props(sc.last)}>
              {t("common.cancel")}
            </Button>
          )}
        </div>
      ) : (
        row.combo && <Keys combo={row.combo} />
      )}
    </ShortcutLine>
  );
}

function ShortcutLine({
  label,
  status,
  children,
}: {
  label: string;
  status?: ReactNode;
  children: ReactNode;
}) {
  return (
    <ListRow>
      <RecordHeading title={label} status={status} actions={children} />
    </ListRow>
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
  const [editing, setEditing] = useState<Editing | null>(null);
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

  // A pending edit needs a visible row and a reachable Cancel action.
  if (editing && !(visible && shown.some((row) => row.id === editing.commandId))) {
    setEditing(null);
  }

  const editingActive = editing !== null;
  return (
    <PinnedList
      className={stylex.props(sc.rows).className}
      controls={
        <FilterBar
          label={t("settings.pane.shortcuts")}
          search={
            <SearchField
              ref={filter}
              aria-label={t("shortcuts.filterAria")}
              placeholder={t("shortcuts.filter")}
              clearLabel={t("common.clearSearch")}
              disabled={editingActive}
              value={query}
              onValueChange={setQuery}
            />
          }
          actions={
            Object.keys(overrides).length > 0 && (
              <Button
                variant="ghost"
                disabled={editingActive}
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
          <RecordGroup variant="list">
            {shownComposer.map(({ id, label, combos }) => (
              <ShortcutLine label={label} key={id}>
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
              </ShortcutLine>
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {shown.length > 0 && (
        <PanelSection title={t("shortcuts.app")}>
          <RecordGroup variant="list">
            {shown.map((row) => (
              <ShortcutRow
                key={row.id}
                row={row}
                editing={editing}
                onEditingChange={setEditing}
                onReturnFocus={(trigger) => {
                  focusReturn.current = { trigger };
                }}
              />
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {shown.length === 0 && shownComposer.length === 0 && (
        <RecordGroup variant="list">
          <EmptyState icon={iconGlyph("search")} title={t("shortcuts.empty")} />
        </RecordGroup>
      )}
    </PinnedList>
  );
}
