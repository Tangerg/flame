import {
  Alert,
  CircleInfo,
  Lightbulb,
  MessageAlert,
  ShieldAlert,
} from "@flame/icons/react";
import type { ReactNode } from "react";
import { Icon, type IconGlyph } from "./font-scale";
import { useMarkdownLabels } from "./markdown-labels";

const CALLOUT = {
  note: CircleInfo,
  tip: Lightbulb,
  important: MessageAlert,
  warning: Alert,
  caution: ShieldAlert,
} as const satisfies Record<string, IconGlyph>;

export type CalloutKind = keyof typeof CALLOUT;

export const CALLOUT_KINDS = Object.keys(CALLOUT) as CalloutKind[];

const MARKER = /^\[!([a-z]+)\](?:[ \t]+|\r?\n|$)(?:\r?\n)?/i;

export function readCalloutMarker(
  text: string,
): { kind: CalloutKind; rest: string } | null {
  const match = MARKER.exec(text);
  if (!match) return null;
  const kind = match[1]!.toLowerCase();
  if (!Object.hasOwn(CALLOUT, kind)) return null;
  return {
    kind: kind as CalloutKind,
    rest: text.slice(match[0].length),
  };
}

export function Callout({
  kind,
  children,
}: {
  kind: CalloutKind;
  children: ReactNode;
}) {
  const { callout } = useMarkdownLabels();
  const glyph = CALLOUT[kind];
  return (
    <div data-slot="callout" data-callout={kind} role="note" dir="auto">
      <p data-slot="callout-title" dir="auto">
        <Icon glyph={glyph} size="sm" aria-hidden />
        {callout[kind]}
      </p>
      {children}
    </div>
  );
}
