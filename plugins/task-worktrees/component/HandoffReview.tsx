import { useLayoutEffect, useRef, type ReactNode, type Ref } from "react";
import type { Translate } from "@flame/component-sdk";
import { ArrowLeft } from "@flame/icons/react";
import type { Handoff, Root } from "@flame/runtime-client/wire";
type LocatedHandoff = Handoff & { location: Root; source: Root };
import {
  Button,
  CodeWrapButton,
  DiffBody,
  DiffFileHeader,
  DiffFileList,
  diffFileRow,
  Facts,
  FormActions,
  Icon,
  isImeKey,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  Select,
  Toolbar,
  type DiffFileSummary,
  ListBox,
  useContentVisible,
} from "@flame/ui";
import type { HandoffFile } from "./handoffFiles";

export interface HandoffReading {
  path?: string;
  layout: "unified" | "split";
  top: number;
}

export interface HandoffBookmark {
  id: string;
  digest: string;
  reading: HandoffReading;
}

export type HandoffPreview =
  | { phase: "loading"; id: string; resume?: HandoffBookmark }
  | { phase: "failed"; id: string; message: string }
  | {
      phase: "ready";
      handoff: LocatedHandoff;
      files: HandoffFile[];
      reading: HandoffReading;
    };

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

export function HandoffReview({
  t,
  preview,
  heading,
  onClose,
  onRefresh,
  onApply,
  onRead,
  busy,
  disabled,
  applying,
  recovery,
  failure,
}: {
  t: Translate;
  preview: HandoffPreview;
  heading: Ref<HTMLHeadingElement>;
  onClose(): void;
  onRefresh(id: string): void;
  onApply(): void;
  onRead(reading: HandoffReading): void;
  busy: boolean;
  disabled: boolean;
  applying: boolean;
  recovery: ReactNode;
  failure?: string;
}) {
  const visible = useContentVisible();
  const ready = preview.phase === "ready" ? preview : undefined;
  const reading = ready?.reading;
  const file = ready?.files.find((item) => item.path === reading?.path);
  const scrollKey = file ?? ready?.handoff;
  const viewport = useRef<HTMLDivElement>(null);
  const positioned = useRef<typeof scrollKey>(undefined);
  const fileHeading = useRef<HTMLHeadingElement>(null);
  const fileList = useRef<HTMLElement>(null);
  const pendingFocus = useRef<
    { target: "file" } | { target: "list"; path: string }
  >(undefined);

  useLayoutEffect(() => {
    const body = viewport.current;
    if (!visible || !body?.clientHeight || positioned.current === scrollKey)
      return;
    positioned.current = scrollKey;
    body.scrollTop = reading?.top ?? 0;
    const focus = pendingFocus.current;
    pendingFocus.current = undefined;
    if (focus?.target === "file")
      fileHeading.current?.focus({ preventScroll: true });
    else if (focus?.target === "list" && fileList.current)
      diffFileRow(fileList.current, focus.path)?.focus();
  }, [visible, scrollKey, reading]);

  function back() {
    if (file && reading) {
      pendingFocus.current = { target: "list", path: file.path };
      onRead({ layout: reading.layout, top: 0 });
    } else {
      onClose();
    }
  }

  const layoutActions =
    file?.patches.some((patch) => patch.hasLines && !patch.binary) &&
    reading ? (
      <>
        <Select
          value={reading.layout}
          onValueChange={(value) =>
            onRead({
              ...reading,
              layout: value === "split" ? "split" : "unified",
              top: viewport.current?.scrollTop ?? reading.top,
            })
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
        <CodeWrapButton labels={{ wrap: t("wrap"), unwrap: t("unwrap") }} />
      </>
    ) : undefined;
  return (
    <Panel
      label={t("preview")}
      bodyViewportRef={viewport}
      bodyScrollKey={scrollKey}
      style={file ? { maxWidth: "none" } : undefined}
      onScrollCapture={(event) => {
        const body = viewport.current;
        if (visible && body?.clientHeight && event.target === body && reading)
          onRead({ ...reading, top: body.scrollTop });
      }}
      onKeyDown={(event) => {
        if (
          busy ||
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        back();
      }}
      controls={
        <>
          {file ? (
            <DiffFileHeader
              ref={fileHeading}
              compact
              file={{ ...fileSummary(file, t), status: undefined }}
            />
          ) : (
            <PanelTitle ref={heading} size="sm" tabIndex={-1}>
              {t("preview")}
            </PanelTitle>
          )}
          <Toolbar label={t("preview")} actions={layoutActions}>
            <Button variant="ghost" size="sm" onClick={back} disabled={busy}>
              <Icon glyph={ArrowLeft} size="sm" />
              {t(file ? "changedFiles" : "title")}
            </Button>
          </Toolbar>
        </>
      }
    >
      {failure && <Metadata role="alert">{failure}</Metadata>}
      {preview.phase === "loading" && (
        <Metadata role="status">{t("previewLoading")}</Metadata>
      )}
      {preview.phase === "failed" && (
        <>
          <Metadata role="alert">{preview.message}</Metadata>
          <FormActions label={t("preview")}>
            <Button
              onClick={() => onRefresh(preview.id)}
              disabled={disabled}
              variant="ghost"
            >
              {t("previewRefresh")}
            </Button>
          </FormActions>
        </>
      )}
      {file && reading ? (
        // The panel owns vertical scrolling. Keep its horizontal code regions
        // from shrinking into vertical scrollers as direct flex children.
        <div>
          {file.patches.map((patch) =>
            patch.hasLines && !patch.binary ? (
              <DiffBody
                key={`${file.path}:${patch.type}`}
                patch={patch.source}
                layout={reading.layout}
                label={file.path}
              />
            ) : (
              <Metadata key={`${file.path}:${patch.type}`}>
                {t(patch.binary ? "binary" : "noTextChanges")}
              </Metadata>
            ),
          )}
        </div>
      ) : (
        ready && (
          <>
            <HandoffDestination handoff={ready.handoff} t={t} />
            <PanelSection title={t("changedFiles")}>
              {ready.files.length === 0 ? (
                <Metadata>{t("noChanges")}</Metadata>
              ) : (
                <DiffFileList
                  ref={fileList}
                  files={ready.files.map((item) => fileSummary(item, t))}
                  label={t("changedFiles")}
                  onSelect={(path) => {
                    pendingFocus.current = { target: "file" };
                    onRead({ path, layout: ready.reading.layout, top: 0 });
                  }}
                />
              )}
            </PanelSection>
            {ready.files.length > 0 && (
              <FormActions label={t("preview")}>
                {recovery ?? (
                  <Button
                    disabled={disabled}
                    onClick={onApply}
                    variant="primary"
                    isPending={applying}
                  >
                    {t("apply")}
                  </Button>
                )}
              </FormActions>
            )}
          </>
        )
      )}
    </Panel>
  );
}

function HandoffDestination({
  handoff,
  t,
}: {
  handoff: LocatedHandoff;
  t: Translate;
}) {
  return (
    <div>
      <Facts
        values={[
          [
            t("taskCheckout"),
            <bdi dir="ltr">
              {handoff.location.hostPath ?? handoff.location.label}
            </bdi>,
          ],
        ]}
      />
      <Metadata>
        {t("base")} <code dir="ltr">{handoff.task.baseCommit}</code>
      </Metadata>
      <Facts
        values={[
          [
            t("destination"),
            <>
              <bdi dir="ltr">
                {handoff.source.hostPath ?? handoff.source.label}
              </bdi>
              <br />
              <Metadata title={t("destinationHead")}>
                <bdi>{handoff.target.branch ?? t("detachedHead")}</bdi>
                {" · "}
                <code>{handoff.target.head}</code>
              </Metadata>
            </>,
          ],
        ]}
      />
    </div>
  );
}
