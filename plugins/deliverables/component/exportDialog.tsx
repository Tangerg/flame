import { useState, type RefObject } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  ChoiceList,
  ChoiceOption,
  FormDialog,
  FormField,
  Metadata,
  Notice,
  Select,
} from "@flame/ui";
import type { Inspection } from "../contracts/content";
import { ASSET_MIME } from "../contracts/media";
import { METHODS } from "../contracts/methods";
import { assessmentChoices, type useRenderSelection } from "./evidence";
import type { ExportV1Input } from "./methods.generated";
import { DialogNotice } from "./notices";
import { preparedFile } from "./useAssetSave";
import type { DocumentRead } from "./types";
import type { DeliverablesState } from "./useDeliverables";

type Format = {
  kind: ExportV1Input["kind"];
  label: string;
  description?: string;
  disabled?: boolean;
};

export function ExportDialog({
  state,
  document: source,
  version,
  hasDraft,
  inspection,
  sheetId,
  view,
  dateTime,
  finalFocus,
  onClose,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  version: string;
  hasDraft: boolean;
  inspection?: Inspection;
  sheetId?: string;
  view: ReturnType<typeof useRenderSelection>;
  dateTime: Intl.DateTimeFormat;
  finalFocus: RefObject<HTMLButtonElement | null>;
  onClose(): void;
  t: Translate;
}) {
  const { document, revision } = source;
  const sheets =
    inspection?.items.filter((item) => item.kind === "sheet") ?? [];
  const pdfs = view.renders.filter((render) =>
    render.assets.some((asset) => asset.mime === ASSET_MIME.pdf),
  );
  const formats: Format[] = [
    { kind: "native", label: t(`format.${revision.format}`) },
  ];
  if (revision.format !== "pdf")
    formats.push({
      kind: "pdf",
      label: "PDF",
      disabled: !pdfs.length,
      description: pdfs.length ? undefined : t("export.needsPreview"),
    });
  if (revision.format === "xlsx" && sheets.length)
    formats.push({ kind: "csv", label: "CSV" });
  formats.push({
    kind: "bundle",
    label: "ZIP",
    description: t(
      view.renders.length ? "export.withPreview" : "export.withoutPreview",
    ),
  });
  const [kind, setKind] = useState<Format["kind"]>("native");
  const [sheet, setSheet] = useState(sheetId ?? sheets[0]?.id);
  const [preview, setPreview] = useState(view.selection?.id);
  const choices = assessmentChoices(
    kind === "pdf" ? pdfs : kind === "bundle" ? view.renders : [],
    dateTime,
  );
  const render = choices.find((choice) => choice.value === preview);
  const sheetPart =
    kind === "csv" ? sheets.find((item) => item.id === sheet)?.id : undefined;
  const disabled = state.blocked || !!state.transfer;
  const missing =
    (kind === "csv" && !sheetPart) ||
    ((kind === "pdf" || choices.length > 0) && !render);
  return (
    <FormDialog
      open
      resumeOnShow
      finalFocus={finalFocus}
      title={t("export.title", { title: document.title })}
      description={version}
      submitLabel={t("common.save")}
      cancelLabel={t("common.cancel")}
      feedback={<DialogNotice state={state} t={t} />}
      isPending={state.commands.some(
        (command) =>
          command.method === METHODS.export && command.state === "active",
      )}
      disabled={disabled || missing}
      onClose={onClose}
      onSubmit={async () => {
        if (disabled || missing) return;
        const asset = await state.run(METHODS.export, {
          id: document.id,
          revision: revision.id,
          kind,
          ...(sheetPart && { sheetPart }),
          ...(render && { renderId: render.value }),
        });
        if (asset) {
          onClose();
          void state.save(preparedFile(asset, source));
        }
      }}
    >
      {hasDraft && <Notice status="warning">{t("export.unsaved")}</Notice>}
      <FormField label={t("author.format")}>
        <ChoiceList
          aria-label={t("author.format")}
          multiple={false}
          value={[kind]}
          values={formats.map((format) => format.kind)}
          disabled={disabled}
          onValueChange={([value]) => {
            const next = formats.find((format) => format.kind === value);
            if (next && !next.disabled) setKind(next.kind);
          }}
        >
          {formats.map((format) => (
            <ChoiceOption
              key={format.kind}
              multiple={false}
              value={format.kind}
              label={format.label}
              description={format.description}
              selected={kind === format.kind}
              disabled={format.disabled}
            />
          ))}
        </ChoiceList>
      </FormField>
      {kind === "csv" && (
        <FormField label={t("author.sheet")}>
          <Select
            placeholder={t("author.sheet")}
            value={sheetPart ?? null}
            onValueChange={setSheet}
            disabled={disabled}
            options={sheets.map(({ id, text }) => ({ value: id, label: text }))}
          />
        </FormField>
      )}
      {choices.length === 1 && render ? (
        <Metadata>
          {t("preview.renderChoice")} · {render.label}
        </Metadata>
      ) : (
        choices.length > 0 && (
          <FormField label={t("preview.renderChoice")}>
            <Select
              placeholder={t("preview.renderChoice")}
              value={render?.value ?? null}
              onValueChange={setPreview}
              disabled={disabled}
              options={choices}
            />
          </FormField>
        )
      )}
    </FormDialog>
  );
}
