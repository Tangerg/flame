import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { ArrowLeft } from "@flame/icons/react";
import type { WorktreeHandoff } from "@flame/runtime-client";
import * as token from "@flame/ui/tokens.stylex";
import {
  Button,
  CodeWrapButton,
  DiffBody,
  DiffFileHeader,
  DiffFileList,
  Facts,
  FormActions,
  Icon,
  isImeKey,
  Metadata,
  PanelSection,
  Select,
  Toolbar,
  type DiffFileSummary,
  ListBox,
} from "@flame/ui";
import type { HandoffFile } from "./handoffFiles";

function fileSummary(file: HandoffFile, t: Translate): DiffFileSummary {
  const binary = file.patches.some((patch) => patch.binary);
  const type = file.patches.length === 1 ? file.patches[0].type : undefined;
  return {
    path: file.path,
    status: binary
      ? t("binary")
      : type === "new"
        ? t("fileAdded")
        : type === "deleted"
          ? t("fileDeleted")
          : undefined,
    added: file.patches.reduce((total, patch) => total + patch.added, 0),
    removed: file.patches.reduce((total, patch) => total + patch.removed, 0),
    binary,
    previous: file.previousPath
      ? { path: file.previousPath, label: t("renamedFrom") }
      : undefined,
  };
}

export function HandoffBack({
  label,
  onBack,
  disabled,
}: {
  label: string;
  onBack(): void;
  disabled?: boolean;
}) {
  return (
    <Button variant="ghost" size="sm" onClick={onBack} disabled={disabled}>
      <Icon glyph={ArrowLeft} size="sm" />
      {label}
    </Button>
  );
}

export function HandoffReview({
  t,
  handoff,
  files,
  onClose,
  onApply,
  applyDisabled,
  applying,
  recovery,
  failure,
}: {
  t: Translate;
  handoff: WorktreeHandoff;
  files: readonly HandoffFile[];
  onClose(): void;
  onApply(): void;
  applyDisabled: boolean;
  applying: boolean;
  recovery: ReactNode;
  failure?: string;
}) {
  const [path, setPath] = useState<string>();
  const [layout, setLayout] = useState<"unified" | "split">("unified");
  const file = files.find((file) => file.path === path);
  const origin = useRef<HTMLButtonElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);

  useLayoutEffect(() => {
    if (file) heading.current?.focus();
    else if (origin.current) {
      origin.current.focus();
      origin.current = null;
    }
  }, [file]);

  const back = file ? () => setPath(undefined) : onClose;
  return (
    <div
      style={{ display: "grid", minWidth: 0, gap: token.layout.contentGap }}
      onKeyDown={(event) => {
        if (
          !file ||
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          applying
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        back();
      }}
    >
      <Toolbar
        label={t("preview")}
        actions={
          file?.patches.some((patch) => patch.hasLines && !patch.binary) ? (
            <>
              <Select
                value={layout}
                onValueChange={(value) =>
                  setLayout(value === "split" ? "split" : "unified")
                }
                items={[
                  { value: "unified", label: t("unified") },
                  { value: "split", label: t("split") },
                ]}
              >
                <Select.Trigger aria-label={t("layout")}>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {(option) => (
                      <ListBox.Item
                        id={option.value}
                        textValue={option.label}
                        disabled={option.disabled}
                      >
                        {option.label}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                    )}
                  </ListBox>
                </Select.Popover>
              </Select>
              <CodeWrapButton
                labels={{ wrap: t("wrap"), unwrap: t("unwrap") }}
              />
            </>
          ) : undefined
        }
      >
        <HandoffBack
          label={t(file ? "changedFiles" : "title")}
          onBack={back}
          disabled={applying}
        />
        {file && (
          <DiffFileHeader
            ref={heading}
            compact
            file={{ ...fileSummary(file, t), status: undefined }}
          />
        )}
      </Toolbar>
      {failure && <Metadata role="alert">{failure}</Metadata>}
      <div
        hidden={file !== undefined}
        style={
          file ? undefined : { display: "grid", gap: token.layout.sectionGap }
        }
      >
        <div>
          <Facts
            values={[
              [
                t("taskCheckout"),
                <bdi dir="ltr">{handoff.worktree.workspace.path}</bdi>,
              ],
            ]}
          />
          <Metadata>
            {t("base")} <code dir="ltr">{handoff.worktree.base}</code>
          </Metadata>
          <Facts
            values={[
              [
                t("destination"),
                <>
                  <bdi dir="ltr">{handoff.worktree.source.path}</bdi>
                  <br />
                  <Metadata title={t("destinationHead")}>
                    <bdi>{handoff.branch ?? t("detachedHead")}</bdi>
                    {" · "}
                    <code>{handoff.head}</code>
                  </Metadata>
                </>,
              ],
            ]}
          />
        </div>
        <PanelSection title={t("changedFiles")}>
          {files.length === 0 ? (
            <Metadata>{t("noChanges")}</Metadata>
          ) : (
            <DiffFileList
              files={files.map((file) => fileSummary(file, t))}
              label={t("changedFiles")}
              onSelect={(path, button) => {
                origin.current = button;
                setPath(path);
              }}
            />
          )}
        </PanelSection>
      </div>
      {file?.patches.map((patch) =>
        patch.binary ? (
          <Metadata key={`${file.path}:${patch.type}`}>{t("binary")}</Metadata>
        ) : patch.hasLines ? (
          <DiffBody
            key={`${file.path}:${patch.type}`}
            patch={patch.source}
            layout={layout}
            label={file.path}
          />
        ) : (
          <Metadata key={`${file.path}:${patch.type}`}>
            {t("noTextChanges")}
          </Metadata>
        ),
      )}
      {!file && files.length > 0 && (
        <FormActions label={t("preview")}>
          {recovery ?? (
            <Button
              disabled={applyDisabled}
              onClick={onApply}
              variant="primary"
              isPending={applying}
            >
              {t("apply")}
            </Button>
          )}
        </FormActions>
      )}
    </div>
  );
}
