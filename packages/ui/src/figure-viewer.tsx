import { Hand, Maximize, X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState, type ReactNode, type RefObject } from "react";
import { Icon } from "./font-scale";
import { LightboxDialog } from "./lightbox-dialog";
import { ToggleButton } from "./toggle-button";
import { space } from "./tokens.stylex";
import { Tooltip } from "./tooltip";
import {
  type ImageViewportLabels,
  ZoomControls,
  ZoomSurface,
} from "./zoom-surface";

const styles = stylex.create({
  panel: {
    display: "flex",
    flexDirection: "column",
    containerType: "inline-size",
    width: "min(92vw, 1400px)",
    height: "min(85dvh, 900px)",
    maxWidth: "none",
    maxHeight: "none",
    padding: 0,
    overflow: "hidden",
  },
  bar: {
    display: "grid",
    gridTemplateColumns: "1fr auto 1fr",
    alignItems: "center",
    flexShrink: 0,
    gap: space.s1,
    padding: space.s2,
  },
  pan: { justifySelf: "start" },
  zoom: {
    gridColumn: { default: "2", "@container (width < 20rem)": "1 / -1" },
    gridRow: { default: "1", "@container (width < 20rem)": "2" },
    justifySelf: "center",
  },
  close: { gridColumn: "3", gridRow: "1", justifySelf: "end" },
});

/** The caller supplies the figure and localized controls for its enlarged view. */
export interface FigureViewerProps {
  label: string;
  labels: ImageViewportLabels & { open: string; pan: string; close: string };
  children: ReactNode;
}

function Figure({
  label,
  labels,
  children,
  focusRef,
  onClose,
}: FigureViewerProps & {
  focusRef: RefObject<HTMLElement | null>;
  onClose(): void;
}) {
  const [hand, setHand] = useState(false);
  return (
    <ZoomSurface
      label={label}
      hand={hand}
      focusRef={focusRef}
      header={
        <div {...stylex.props(styles.bar)}>
          <Tooltip>
            <ToggleButton
              aria-label={labels.pan}
              pressed={hand}
              onPressedChange={setHand}
              variant="ghost"
              isIconOnly
              size="md"
              {...stylex.props(styles.pan)}
            >
              <Icon glyph={Hand} />
            </ToggleButton>
            <Tooltip.Content>{labels.pan}</Tooltip.Content>
          </Tooltip>
          <div {...stylex.props(styles.zoom)}>
            <ZoomControls labels={labels} />
          </div>
          <Tooltip.Button
            aria-label={labels.close}
            variant="ghost"
            isIconOnly
            size="md"
            onClick={onClose}
            {...stylex.props(styles.close)}
          >
            <Icon glyph={X} />
          </Tooltip.Button>
        </div>
      }
    >
      {children}
    </ZoomSurface>
  );
}

/** Keeps figure content under the caller’s control while the reader pans and zooms. */
export function FigureViewer(props: FigureViewerProps) {
  const [open, setOpen] = useState(false);
  const focusRef = useRef<HTMLElement>(null);
  return (
    <LightboxDialog
      open={open}
      onOpenChange={setOpen}
      title={props.label}
      styles={styles.panel}
      initialFocus={focusRef}
      trigger={
        <Tooltip.Button
          aria-label={props.labels.open}
          aria-haspopup="dialog"
          variant="ghost"
          size="sm"
          isIconOnly
        >
          <Icon glyph={Maximize} />
        </Tooltip.Button>
      }
    >
      <Figure {...props} focusRef={focusRef} onClose={() => setOpen(false)} />
    </LightboxDialog>
  );
}
