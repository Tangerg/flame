import { useLayoutEffect, useState, type RefObject } from "react";
import { z } from "zod";
import {
  codeLabels,
  imageLabels,
  type PluginComponentProps,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import {
  SourceDetails,
  DialogPresence,
  Facts,
  ImageGallery,
  ReaderDialog,
  RecordBody,
  useContentVisible,
} from "@flame/ui";
import { fontSize } from "@flame/ui/tokens.stylex";
import { catalogs } from "./catalogs";

export type TerminalCapture = {
  kind: "terminal";
  label: string;
  directory: string;
  text: string;
};

export type PageCapture = {
  kind: "selection" | "inspect" | "diagnostics";
  label: string;
  url?: string;
  title?: string;
  text: string;
};

type TextCapture = PageCapture | TerminalCapture;

export type ScreenCapture = {
  kind: "screenshot";
  title?: string;
  image: string;
};

const details = z.object({
  tag: z.string(),
  id: z.string(),
  role: z.string().nullable(),
  label: z.string().nullable(),
  text: z.string(),
  bounds: z.tuple([z.int(), z.int(), z.int(), z.int()]),
});

function readElement(raw: string) {
  try {
    return details.safeParse(JSON.parse(raw)).data;
  } catch (error) {
    // The 4,000-character limit can cut the JSON inside a string.
    if (error instanceof SyntaxError) return;
    throw error;
  }
}

function Output({ text }: { text: string }) {
  return (
    <pre
      data-copyable=""
      style={{
        margin: 0,
        fontSize: fontSize.uiSm,
        whiteSpace: "pre-wrap",
        overflowWrap: "anywhere",
      }}
    >
      {text}
    </pre>
  );
}

function ElementDetails({ raw, t }: { raw: string; t: Translate }) {
  const element = readElement(raw);
  if (!element) return <Output text={raw} />;
  const [x, y, width, height] = element.bounds;
  return (
    <>
      {element.text && <RecordBody>{element.text}</RecordBody>}
      <Facts
        layout="rows"
        values={[
          [t("element.tag"), "<" + element.tag + ">"],
          [t("element.id"), element.id || null],
          [t("element.label"), element.label || null],
          [t("element.role"), element.role || null],
          [t("element.size"), width + " × " + height + " px"],
          [t("element.position"), "x " + x + ", y " + y],
        ]}
      />
      <SourceDetails
        summary={t("element.raw")}
        language="json"
        labels={codeLabels(t, t("common.copyDetails"))}
      >
        {raw}
      </SourceDetails>
    </>
  );
}

type PreviewProps = PluginComponentProps & {
  trigger: RefObject<HTMLElement | null>;
  dismiss(): void;
  returnFocus(): HTMLElement | null | undefined;
};

function restore({ trigger, returnFocus }: PreviewProps) {
  const origin = trigger.current;
  return origin?.isConnected && !origin.matches(":disabled")
    ? origin
    : (returnFocus() ?? false);
}

function reference(value: TextCapture) {
  return {
    label: value.label,
    text:
      value.kind === "terminal"
        ? value.directory + "\n" + value.text
        : [value.url, value.title, value.text].filter(Boolean).join("\n"),
  };
}

export function Snapshot(props: PreviewProps & { value?: TextCapture }) {
  const { value, dismiss, context, locale } = props;
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const [refused, setRefused] = useState(false);
  useLayoutEffect(() => setRefused(false), [value]);
  return (
    <DialogPresence>
      {visible && value && (
        <ReaderDialog
          open
          size="lg"
          title={value.label}
          source={
            value.kind === "terminal"
              ? value.directory
              : [value.title, value.url].filter(Boolean).join("\n")
          }
          closeLabel={t("common.close")}
          onClose={dismiss}
          finalFocus={() => restore(props)}
          action={
            context.composer && {
              label: t("attach"),
              onClick: () => {
                if (context.composer?.addReference(reference(value))) {
                  dismiss();
                } else {
                  setRefused(true);
                }
              },
              failure: refused ? t("composerUnavailable") : undefined,
            }
          }
        >
          {value.kind === "inspect" ? (
            <ElementDetails raw={value.text} t={t} />
          ) : value.kind === "selection" ? (
            value.text
          ) : (
            <Output text={value.text} />
          )}
        </ReaderDialog>
      )}
    </DialogPresence>
  );
}

function imageFile(source: string) {
  const bytes = Uint8Array.from(atob(source), (ch) => ch.charCodeAt(0));
  return new File([bytes], "viewport.jpg", { type: "image/jpeg" });
}

export function Screenshot(props: PreviewProps & { value?: ScreenCapture }) {
  const { value, dismiss, context, locale } = props;
  const t = useTranslator(catalogs, locale);
  const [refused, setRefused] = useState(false);
  useLayoutEffect(() => setRefused(false), [value]);
  return (
    <ImageGallery
      open={!!value}
      onOpenChange={(open) => {
        if (!open) dismiss();
      }}
      finalFocus={() => restore(props)}
      label={value?.title || t("screenshot")}
      labels={imageLabels(t)}
      image={
        value && {
          src: "data:image/jpeg;base64," + value.image,
          alt: t("screenshot"),
        }
      }
      action={
        value &&
        context.composer?.addImage && {
          label: t("attach"),
          onClick: () => {
            if (context.composer?.addImage?.(imageFile(value.image))) {
              dismiss();
            } else {
              setRefused(true);
            }
          },
          failure: refused ? { message: t("composerUnavailable") } : undefined,
        }
      }
    />
  );
}
