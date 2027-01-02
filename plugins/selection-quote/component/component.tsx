import { useEffect } from "react";
import { Quote } from "@flame/icons/react";
import { firstLineLabel } from "@flame/ui";
import {
  useTranslator,
  type ComposerReference,
  type PluginComponentProps,
  type TextSelectionInvocation,
} from "@flame/component-sdk";
import { codeReference } from "@flame/component-sdk/view-reference";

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
    return { label: firstLineLabel(body, 60), text: quote };
  }
  if (source.kind === "tool-output") {
    return { label: firstLineLabel(body, 60), text: codeReference(body) };
  }
  const { reference } = source;
  return {
    label: reference.slice(reference.lastIndexOf("/") + 1),
    text: codeReference(body, reference),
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
