import { useEffect } from "react";
import { Quote } from "@flame/icons/react";
import {
  useTranslator,
  type ComposerReference,
  type PluginComponentProps,
  type TextSelectionInvocation,
} from "@flame/component-sdk";

const catalogs = {
  en: { quote: "Quote in message" },
  de: { quote: "In Nachricht zitieren" },
  es: { quote: "Citar en el mensaje" },
  fr: { quote: "Citer dans le message" },
  ja: { quote: "メッセージに引用" },
  ko: { quote: "메시지에 인용" },
  zh: { quote: "引用到消息" },
  "zh-TW": { quote: "引用到訊息" },
};

function excerpt(text: string): string {
  const line = text
    .split("\n")
    .map((candidate) => candidate.trim())
    .find(Boolean)!;
  const characters = [...line];
  return characters.length > 60 ? `${characters.slice(0, 60).join("")}…` : line;
}

function quoteReference({
  source,
  text,
}: TextSelectionInvocation): ComposerReference {
  const body = text.trimEnd();
  if (source.kind === "message") {
    const quote = body
      .split("\n")
      .map((line) => (line ? `> ${line}` : ">"))
      .join("\n");
    return { label: excerpt(body), text: quote };
  }
  let fence = "```";
  for (const match of body.matchAll(/`+/g)) {
    if (match[0].length >= fence.length) fence = match[0] + "`";
  }
  const block = [fence, body, fence].join("\n");
  if (source.kind === "tool-output") {
    return { label: excerpt(body), text: block };
  }
  const { reference } = source;
  return {
    label: reference.slice(reference.lastIndexOf("/") + 1),
    text: `\`${reference}\`\n${block}`,
  };
}

export function SelectionQuote({ context, locale }: PluginComponentProps) {
  const { registerTextSelectionAction } = context;
  const t = useTranslator(catalogs, locale);
  useEffect(
    () =>
      registerTextSelectionAction({
        id: "quote-in-message",
        label: t("quote"),
        glyph: Quote,
        // macOS reserves Shift-Command-Q for system logout.
        combo: "Ctrl+Shift+Q",
        run: (selection) => {
          selection.composer.addReference(quoteReference(selection));
        },
      }),
    [registerTextSelectionAction, t],
  );
  return null;
}
