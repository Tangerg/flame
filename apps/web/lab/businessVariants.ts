import type { ComposerImageAttachment } from "@/features/composer/public/attachments";
import type { DotTone } from "@/lib/tone";
import type { LabVariant } from "./story";
import { businessMessages as messages } from "./businessMessages";

export const statusTones = [
  "idle",
  "running",
  "waiting",
  "ok",
  "err",
] as const satisfies readonly DotTone[];

export const statusVariants = [
  { id: "all", title: messages.variants.all, longLabel: false },
  { id: "long", title: messages.variants.long, longLabel: true },
] as const;

type NavigationVariant = LabVariant & {
  readonly detail: boolean;
  readonly longLabel: boolean;
  readonly disabled: boolean;
};

export const navigationVariants = [
  {
    id: "default",
    title: messages.variants.default,
    detail: false,
    longLabel: false,
    disabled: false,
  },
  {
    id: "details",
    title: messages.variants.details,
    detail: true,
    longLabel: false,
    disabled: false,
  },
  {
    id: "long",
    title: messages.variants.long,
    detail: true,
    longLabel: true,
    disabled: false,
  },
  {
    id: "disabled",
    title: messages.variants.disabled,
    detail: false,
    longLabel: false,
    disabled: true,
  },
] as const satisfies readonly NavigationVariant[];

export const referenceVariants = [
  { id: "short", title: messages.variants.short, long: false },
  { id: "long", title: messages.variants.long, long: true },
] as const satisfies readonly (LabVariant & { long: boolean })[];

export const composerVariants = [
  {
    id: "default",
    title: messages.variants.default,
    disabled: false,
    compact: false,
    longLabel: false,
  },
  {
    id: "disabled",
    title: messages.variants.disabled,
    disabled: true,
    compact: false,
    longLabel: false,
  },
  {
    id: "compact",
    title: messages.variants.compact,
    disabled: false,
    compact: true,
    longLabel: false,
  },
  { id: "long", title: messages.variants.long, disabled: false, compact: false, longLabel: true },
] as const;

type AttachmentVariantId =
  Exclude<ComposerImageAttachment["status"], "ready"> | "reference" | "mixed";

export const attachmentVariants = [
  { id: "pending", title: messages.variants.pending },
  { id: "failed", title: messages.variants.failure },
  { id: "reference", title: messages.variants.reference },
  { id: "mixed", title: messages.variants.mixed },
] as const satisfies readonly (LabVariant & { id: AttachmentVariantId })[];

export const launcherVariants = [{ id: "default", title: messages.variants.default }] as const;

export function businessVariant<T extends LabVariant>(variants: readonly T[], id: string): T {
  const selected = variants.find((variant) => variant.id === id);
  if (!selected) throw new Error(`Unknown business preview variant: ${id}`);
  return selected;
}
