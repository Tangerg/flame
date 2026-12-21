import type { ComponentType, ReactNode } from "react";
import type { AssistantBlockInput } from "@flame/component-sdk";
import { defineExtensionPoint } from "@/extensions/contracts";
import type { Label } from "@/lib/i18n/index";
import type { AssistantTextSource } from "@/features/agent/public/contentBlock";

export interface AssistantBlockProps {
  source: AssistantTextSource;
  input: AssistantBlockInput;
  fallback: ReactNode;
}

export const ASSISTANT_BLOCK_RENDERER = defineExtensionPoint<{
  id: string;
  title: Label;
  localizedTitles?: Readonly<Record<string, string>>;
  language: string;
  component: ComponentType<AssistantBlockProps>;
}>({
  id: "flame.chat.assistantBlockRenderer",
  keying: "single",
});
