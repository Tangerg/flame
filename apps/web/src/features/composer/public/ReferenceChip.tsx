import type { ReactElement } from "react";
import {
  readReferenceSource,
  readViewSource,
  type InstalledViewTarget,
} from "@flame/component-sdk/view-reference";
import { AttachedText } from "@/features/composer/public/AttachedText";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
import { useWorkspaceViews, type WorkspaceViewSpec } from "@/features/workspace/public/views";
import { readFileReference, type FileReference } from "@/features/workspace/public/fileReference";
import { Chip, fileIconName, type IconName } from "@/ui/index";
import { useT } from "@/lib/i18n/index";
import { readTranscriptSource, type TranscriptSource } from "@/ui/agent/transcript-source";

type ReferenceSource = InstalledViewTarget | TranscriptSource | FileReference;

function sourceIcon(source: ReferenceSource, views: WorkspaceViewSpec[]): IconName {
  if (!("kind" in source))
    return views.find(({ id }) => id === source.view)?.dock?.icon ?? "panel-r";
  switch (source.kind) {
    case "file":
      return fileIconName(source.path);
    case "message":
      return "chat";
    case "tool":
      return "file-output";
  }
}

function readReference(text: string): { source?: ReferenceSource; body: string } {
  const reference = readReferenceSource(text);
  const source =
    reference &&
    (readFileReference(reference.link) ??
      readTranscriptSource(reference.link) ??
      readViewSource(reference.link, new URL(window.location.href)));
  return source ? { source, body: reference.text } : { body: text };
}

interface Quote {
  text: string;
  origin?: string;
  code?: boolean;
}

const FENCED = /^(?:`([^`\n]+)`\n)?(`{3,})\n([\s\S]*)\n\2$/u;

/** A quote without the marks that tell a model what it is. */
function readQuote(text: string): Quote {
  const fenced = FENCED.exec(text);
  if (fenced) return { origin: fenced[1], text: fenced[3]!, code: true };
  const lines = text.split("\n");
  if (lines.every((line) => line.startsWith(">")))
    return { text: lines.map((line) => line.replace(/^> ?/u, "")).join("\n") };
  return { text };
}

function webAddress(text: string): URL | undefined {
  const address = URL.parse(text);
  if (address?.protocol === "https:" || address?.protocol === "http:") return address;
}

interface QuoteChipProps {
  label: string;
  detail?: string;
  quote: Quote;
  icon: IconName;
  onOpen?: (trigger: HTMLElement) => void;
  onRemove?: () => void;
  removeLabel: string;
}

function QuoteChip({ label, quote, icon, onOpen, ...remove }: QuoteChipProps) {
  // A card would only repeat a quote as short as its label.
  if (quote.text.trim() === label)
    return (
      <Chip icon={icon} onClick={onOpen && ((event) => onOpen(event.currentTarget))} {...remove}>
        {label}
      </Chip>
    );
  return (
    <AttachedText label={label} {...quote} onPress={onOpen}>
      <Chip icon={icon} hint={false} {...remove}>
        {label}
      </Chip>
    </AttachedText>
  );
}

function SourcedQuoteChip({
  source,
  ...chip
}: Omit<QuoteChipProps, "icon" | "onOpen"> & { source: ReferenceSource }) {
  const views = useWorkspaceViews();
  const openSource = useOpenReferenceSource();
  const t = useT();
  const position = "kind" in source && source.kind !== "file" && source.occurrence;
  return (
    <QuoteChip
      icon={sourceIcon(source, views)}
      detail={position ? t("composer.reference.occurrence", { position }) : undefined}
      onOpen={(trigger) => void openSource(source, trigger, { quote: chip.quote.text })}
      {...chip}
    />
  );
}

/** Quoted material. It shows its text on hover, and a press goes to where it came from. */
export function ReferenceChip({
  label,
  text,
  onRemove,
}: {
  label: string;
  text: string;
  onRemove?: () => void;
}): ReactElement {
  const t = useT();
  const remove = { onRemove, removeLabel: t("composer.reference.remove") };
  const page = webAddress(text);
  if (page)
    return (
      <Chip icon="globe" href={page.href} hint={page.href} {...remove}>
        {label === text ? page.host + page.pathname.replace(/\/$/u, "") : label}
      </Chip>
    );
  const { source, body } = readReference(text);
  const chip = { label, quote: readQuote(body), ...remove };
  return source ? (
    <SourcedQuoteChip source={source} {...chip} />
  ) : (
    <QuoteChip icon="quote" {...chip} />
  );
}
