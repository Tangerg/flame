import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { vocab } from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { viewStyles as vs } from "@/features/workspace/ui/viewStyles";
export interface ViewHeaderProps {
  navigation?: ReactNode;
  icon?: ReactNode;
  identity?: ReactNode;
  sub?: ReactNode;
  controls?: ReactNode;
  actions?: ReactNode;
}

export function ViewHeader({
  navigation,
  icon,
  identity,
  sub,
  controls,
  actions,
}: ViewHeaderProps) {
  const hasIdentity = icon !== undefined || identity !== undefined || sub !== undefined;
  const hasControls =
    controls !== undefined || actions !== undefined || (!hasIdentity && navigation !== undefined);
  if (!hasIdentity && !hasControls) return null;
  return (
    <header data-slot="workspace-view-header" {...stylex.props(vs.contentHeader)}>
      {hasIdentity && (
        <div {...stylex.props(vs.headerIdentity, typeStep.uiSm)}>
          {icon !== undefined && <span {...stylex.props(vs.headerIcon)}>{icon}</span>}
          {identity !== undefined && <span {...stylex.props(vs.headerName)}>{identity}</span>}
          {navigation !== undefined && (
            <div {...stylex.props(vs.headerNavigation)}>{navigation}</div>
          )}
          {sub !== undefined && (
            <span {...stylex.props(vs.headerMetadata, vocab.muted, typeStep.uiXs)}>{sub}</span>
          )}
        </div>
      )}
      {hasControls && (
        <div data-slot="workspace-view-controls" {...stylex.props(vs.headerControls)}>
          {!hasIdentity && navigation}
          {controls}
          {actions !== undefined && <div {...stylex.props(vs.headerActions)}>{actions}</div>}
        </div>
      )}
    </header>
  );
}
