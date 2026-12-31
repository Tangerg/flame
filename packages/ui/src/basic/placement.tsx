import { use, useMemo, type ReactNode } from "react";
import {
  FallbackFocusContext,
  useContentVisible,
  useFallbackFocus,
  VisibleContext,
  type FallbackFocus,
} from "../content-visibility";
import { HeadingLevel, useHeadingLevel } from "../heading-level";
import { PanelHost, usePanelHostDensity, type PanelDensity } from "./panel";
import { DetailContext, SurfaceContext } from "../surface-context";

/**
 * Facts that belong to where a subtree is shown rather than to the app. A
 * separately rooted subtree, such as an installed component, sees none of its
 * mount site's providers, so the host reads them there and re-provides them.
 */
export interface Placement {
  density: PanelDensity | null;
  visible: boolean;
  fallbackFocus: FallbackFocus;
  headingLevel: number;
  onSurface: boolean;
  isDetail: boolean;
}

export function usePlacement(): Placement {
  const density = usePanelHostDensity();
  const visible = useContentVisible();
  const fallbackFocus = useFallbackFocus();
  const headingLevel = useHeadingLevel();
  const onSurface = use(SurfaceContext);
  const isDetail = use(DetailContext);
  return useMemo(
    () => ({
      density,
      visible,
      fallbackFocus,
      headingLevel,
      onSurface,
      isDetail,
    }),
    [density, visible, fallbackFocus, headingLevel, onSurface, isDetail],
  );
}

export function Placed({
  placement,
  children,
}: {
  placement: Placement;
  children: ReactNode;
}) {
  const content = (
    <VisibleContext value={placement.visible}>
      <FallbackFocusContext value={placement.fallbackFocus}>
        <SurfaceContext value={placement.onSurface}>
          <DetailContext value={placement.isDetail}>
            <HeadingLevel value={placement.headingLevel}>
              {children}
            </HeadingLevel>
          </DetailContext>
        </SurfaceContext>
      </FallbackFocusContext>
    </VisibleContext>
  );
  return placement.density ? (
    <PanelHost density={placement.density}>{content}</PanelHost>
  ) : (
    content
  );
}
