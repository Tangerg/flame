import { Pencil, Plus, Search } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  MODIFIER_ALIASES,
  normalizeHotkey,
  formatForDisplay,
  useHotkeyRecorder,
} from "@tanstack/react-hotkeys";
import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import { actionVisibility } from "../action-visibility";
import { Button } from "../basic/button";
import { useContentVisible } from "../content-visibility";
import { Icon } from "../basic/font-scale";
import { ListRow } from "../basic/list-row";
import { PanelSection } from "../basic/panel";
import { RecordGroup, RecordHeading, RecordMeta } from "../basic/records";
import { SearchList, type SearchListProps } from "./search-list";
import { ShortcutKeys, shortcutLabel } from "../basic/shortcut-keys";
import { Input } from "../basic/text-field";
import { color, layout, space, type as typeStep } from "../tokens.stylex";

const styles = stylex.create({
  rows: { "--layout-row-padding": space.s1 },
  controls: {
    "--ghost-hang-end": 1,
    display: "flex",
    flexWrap: "wrap",
    minWidth: 0,
    alignItems: "center",
    gap: layout.controlGap,
  },
  alternative: { display: "inline-flex", alignItems: "center", gap: space.s2 },
  alternativeLead: { color: color.muted },
  recorder: { width: "12em", maxWidth: "100%" },
});

export type ShortcutItem = { id: string; label: string } & (
  | { editable: true; combo?: string; overridden?: boolean }
  | { editable?: false; combos: readonly string[] }
);

export type ShortcutEdit =
  { kind: "assign"; combo: string | null } | { kind: "restore" };

export interface ShortcutReplacement {
  commandId: string;
  combo: string;
}

export interface ShortcutConflict {
  combo: string;
  message: string;
  replaceId?: string;
}

export interface ShortcutListProps {
  label: string;
  search: Pick<
    SearchListProps["search"],
    "label" | "placeholder" | "clearLabel"
  >;
  groups: readonly { label: string; items: readonly ShortcutItem[] }[];
  labels: {
    edit(action: string): string;
    or: string;
    empty: string;
    recording: string;
    cancel: string;
    reset: string;
    resetAll: string;
    replace: string;
    recordAgain: string;
  };
  onEdit(
    id: string,
    edit: ShortcutEdit,
    replacement?: ShortcutReplacement,
  ): ShortcutConflict | undefined;
  onResetAll?(): void;
}

type Editing =
  | { commandId: string; kind: "recording" }
  | {
      commandId: string;
      kind: "conflict";
      edit: ShortcutEdit;
      conflict: ShortcutConflict;
    };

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

function filterGroups(groups: ShortcutListProps["groups"], query: string) {
  const term = query.trim().toLowerCase();
  const keys = shortcutSearchText(term);
  function matches(combo: string) {
    const normalized = normalizeHotkey(combo);
    return [
      combo,
      formatForDisplay(normalized),
      formatForDisplay(normalized, { useSymbols: false }),
    ].some((text) => shortcutSearchText(text).includes(keys));
  }
  return groups
    .map(({ label, items }) => ({
      label,
      items: term
        ? items.filter(
            (item) =>
              item.label.toLowerCase().includes(term) ||
              (item.editable
                ? item.combo && matches(item.combo)
                : item.combos.some(matches)),
          )
        : items,
    }))
    .filter((group) => group.items.length > 0);
}

function FixedKeys({ combos, or }: { combos: readonly string[]; or: string }) {
  return (
    <span {...stylex.props(styles.controls)}>
      {combos.map((combo, index) => (
        <span key={combo} {...stylex.props(styles.alternative)}>
          {index > 0 && (
            <span {...stylex.props(styles.alternativeLead, typeStep.uiSm)}>
              {or}
            </span>
          )}
          <ShortcutKeys combo={combo} />
        </span>
      ))}
    </span>
  );
}

function ShortcutRow({
  row,
  editing,
  labels,
  onEdit,
  onEditingChange,
  onReturnFocus,
}: Pick<ShortcutListProps, "labels" | "onEdit"> & {
  row: Extract<ShortcutItem, { editable: true }>;
  editing: Editing | null;
  onEditingChange(editing: Editing | null): void;
  onReturnFocus(trigger: RefObject<HTMLButtonElement | null>): void;
}) {
  const change = useRef<HTMLButtonElement>(null);
  const restore = useRef<HTMLButtonElement>(null);
  const recordingInput = useRef<HTMLInputElement>(null);
  const statusId = useId();
  const keysId = useId();
  const mine = editing?.commandId === row.id ? editing : null;
  const review = mine?.kind === "conflict" ? mine : undefined;
  const conflict = review?.conflict;
  const replacement =
    conflict?.replaceId !== undefined
      ? { commandId: conflict.replaceId, combo: conflict.combo }
      : undefined;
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
    const conflict = onEdit(row.id, edit, replacement);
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
  const active = mine?.kind === "recording";
  useEffect(() => {
    if (active) startRecording();
    return stopRecording;
  }, [active, startRecording, stopRecording]);

  const editLabel = labels.edit(row.label);
  return (
    <ListRow>
      <RecordHeading
        title={row.label}
        status={
          mine && (
            <span role="status" id={statusId}>
              <RecordMeta tone={conflict ? "warning" : "default"}>
                {conflict?.message ?? labels.recording}
              </RecordMeta>
            </span>
          )
        }
        controls={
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
            {...stylex.props(styles.controls)}
          >
            {!mine && row.overridden && (
              <Button
                ref={restore}
                variant="ghost"
                size="sm"
                disabled={locked}
                onClick={() => applyEdit({ kind: "restore" })}
              >
                {labels.reset}
              </Button>
            )}
            {!mine && (
              <Button
                ref={change}
                disabled={locked}
                aria-label={editLabel}
                aria-describedby={row.combo ? keysId : undefined}
                onClick={beginRecording}
                variant="ghost"
                size="sm"
              >
                <Icon
                  glyph={row.combo ? Pencil : Plus}
                  size="sm"
                  data-on-approach=""
                  {...stylex.props(actionVisibility.shown)}
                />
                {row.combo && <ShortcutKeys combo={row.combo} id={keysId} />}
              </Button>
            )}
            {mine && (
              <Input
                ref={recordingInput}
                autoFocus
                aria-label={editLabel}
                aria-describedby={statusId}
                value={displayedCombo ? shortcutLabel(displayedCombo) : ""}
                readOnly
                {...stylex.props(styles.recorder)}
              />
            )}
            {review && replacement && (
              <Button
                variant="primary"
                size="sm"
                onClick={() => applyEdit(review.edit, replacement)}
              >
                {labels.replace}
              </Button>
            )}
            {review?.edit.kind === "assign" && (
              <Button variant="ghost" size="sm" onClick={beginRecording}>
                {labels.recordAgain}
              </Button>
            )}
            {mine && (
              <Button variant="ghost" size="sm" onClick={cancelEditing}>
                {labels.cancel}
              </Button>
            )}
          </div>
        }
      />
    </ListRow>
  );
}

export function ShortcutList({
  label,
  groups,
  labels,
  search,
  onEdit,
  onResetAll,
}: ShortcutListProps) {
  const visible = useContentVisible();
  const filter = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [editing, setEditing] = useState<Editing | null>(null);
  const focusReturn = useRef<
    { trigger: RefObject<HTMLButtonElement | null> | null } | undefined
  >(undefined);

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

  const shown = useMemo(() => filterGroups(groups, query), [groups, query]);
  if (
    editing &&
    (!visible ||
      !shown.some(({ items }) =>
        items.some((item) => item.editable && item.id === editing.commandId),
      ))
  ) {
    setEditing(null);
  }
  return (
    <SearchList
      className={stylex.props(styles.rows).className}
      label={label}
      search={{
        ...search,
        ref: filter,
        value: query,
        onValueChange: setQuery,
        disabled: !!editing,
      }}
      actions={
        onResetAll && (
          <Button
            variant="ghost"
            disabled={!!editing}
            onClick={() => {
              focusReturn.current = { trigger: null };
              onResetAll();
            }}
          >
            {labels.resetAll}
          </Button>
        )
      }
      empty={shown.length === 0 && { icon: Search, title: labels.empty }}
    >
      {shown.map((group) => (
        <PanelSection title={group.label} key={group.label}>
          <RecordGroup variant="list">
            {group.items.map((row) =>
              row.editable ? (
                <ShortcutRow
                  key={row.id}
                  row={row}
                  labels={labels}
                  editing={editing}
                  onEditingChange={setEditing}
                  onEdit={onEdit}
                  onReturnFocus={(trigger) => {
                    focusReturn.current = { trigger };
                  }}
                />
              ) : (
                <ListRow key={row.id}>
                  <RecordHeading
                    title={row.label}
                    controls={<FixedKeys combos={row.combos} or={labels.or} />}
                  />
                </ListRow>
              ),
            )}
          </RecordGroup>
        </PanelSection>
      ))}
    </SearchList>
  );
}
