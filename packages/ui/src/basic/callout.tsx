import {
  Alert,
  CircleInfo,
  Lightbulb,
  MessageAlert,
  ShieldAlert,
} from "@flame/icons/react";
import type { ReactNode } from "react";
import { Icon, type IconGlyph } from "./font-scale";
import { useMarkdownLabels } from "../markdown-labels";
import type { CalloutKind } from "../markdown-syntax";

const GLYPHS: Readonly<Record<CalloutKind, IconGlyph>> = {
  note: CircleInfo,
  tip: Lightbulb,
  important: MessageAlert,
  warning: Alert,
  caution: ShieldAlert,
};

export function Callout({
  kind,
  children,
}: {
  kind: CalloutKind;
  children: ReactNode;
}) {
  const { callout } = useMarkdownLabels();
  return (
    <div data-slot="callout" data-callout={kind} role="note" dir="auto">
      <p data-slot="callout-title" dir="auto">
        <Icon glyph={GLYPHS[kind]} size="sm" aria-hidden />
        {callout[kind]}
      </p>
      {children}
    </div>
  );
}
