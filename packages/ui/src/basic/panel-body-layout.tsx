import { Component, type ReactNode, type RefObject } from "react";

type PanelBodyPosition = number | "end";

interface PanelBodyLayoutProps {
  viewport: RefObject<HTMLDivElement | null> | undefined;
  scrollKey: object | undefined;
  compact: boolean;
  visible: boolean;
  children: ReactNode;
}

interface PanelBodySnapshot {
  body: HTMLDivElement;
  position: PanelBodyPosition;
  fromBookmark: boolean;
}

interface PanelBodyFrame {
  width: number;
  height: number;
  limit: number;
  top: number;
}

interface PanelBodyReading extends PanelBodyFrame {
  position: PanelBodyPosition;
}

interface PanelBodyTracking {
  body: HTMLDivElement;
  scrollKey: object | undefined;
  settled?: PanelBodyReading;
  stop(): void;
}

const SCROLL_EDGE_TOLERANCE = 1;

function panelBodyFrame(body: HTMLDivElement): PanelBodyFrame {
  const {
    clientWidth: width,
    clientHeight: height,
    scrollHeight,
    scrollTop: top,
  } = body;
  return { width, height, limit: Math.max(0, scrollHeight - height), top };
}

function nativePanelPosition({
  limit,
  top,
}: PanelBodyFrame): PanelBodyPosition {
  if (limit === 0 || top <= 0) return 0;
  return limit - top <= SCROLL_EDGE_TOLERANCE ? "end" : top;
}

function samePanelBodySize(left: PanelBodyFrame, right: PanelBodyFrame) {
  return left.width === right.width && left.height === right.height;
}

function movedPanelBody(left: PanelBodyFrame, right: PanelBodyFrame) {
  return Math.abs(left.top - right.top) > SCROLL_EDGE_TOLERANCE;
}

function positionPanelBody(
  body: HTMLDivElement,
  frame: PanelBodyFrame,
  position: PanelBodyPosition,
) {
  const top =
    position === "end" ? frame.limit : Math.min(position, frame.limit);
  if (Math.abs(frame.top - top) > SCROLL_EDGE_TOLERANCE) {
    body.scrollTo({ top, behavior: "instant" });
  }
}

function heldPanelPosition(position: PanelBodyPosition, frame: PanelBodyFrame) {
  return position === "end"
    ? frame.limit === 0
    : position > frame.limit || position - frame.top > SCROLL_EDGE_TOLERANCE;
}

function panelPositionAtSameWidth(
  settled: PanelBodyReading,
  frame: PanelBodyFrame,
): PanelBodyPosition {
  // A content change can move the end while the native offset stays put.
  return heldPanelPosition(settled.position, settled) &&
    !movedPanelBody(settled, frame)
    ? settled.position
    : nativePanelPosition(frame);
}

function panelPositionAfterReflow(
  body: HTMLDivElement,
  frame: PanelBodyFrame,
  position: PanelBodyPosition,
  fromBookmark: boolean,
): PanelBodyPosition {
  if (
    position === "end" ||
    position === 0 ||
    (fromBookmark && position <= frame.limit)
  ) {
    positionPanelBody(body, frame, position);
    return position;
  }
  if (fromBookmark || frame.limit === 0) return position;
  // An interior native offset may represent the browser's reading anchor.
  return position > frame.limit &&
    Math.abs(frame.top - frame.limit) <= SCROLL_EDGE_TOLERANCE
    ? position
    : nativePanelPosition(frame);
}

/** Keeps the reader's place in a panel's body while its width or density changes. */
export class PanelBodyLayout extends Component<
  PanelBodyLayoutProps,
  unknown,
  PanelBodySnapshot | null
> {
  private tracking?: PanelBodyTracking;

  override componentDidMount() {
    this.observeBody(null);
  }

  // Explicit presentation can clamp the old offset in the mutation phase.
  override getSnapshotBeforeUpdate(
    previous: PanelBodyLayoutProps,
  ): PanelBodySnapshot | null {
    const { viewport, scrollKey, compact, visible } = this.props;
    if (
      !visible ||
      !previous.visible ||
      previous.compact === compact ||
      previous.viewport !== viewport ||
      previous.scrollKey !== scrollKey
    ) {
      return null;
    }

    const body = viewport?.current;
    if (!body?.isConnected) return null;
    const frame = panelBodyFrame(body);
    if (frame.width <= 0 || frame.height <= 0) return null;
    const settled =
      this.tracking?.body === body ? this.tracking.settled : undefined;
    const position = settled
      ? samePanelBodySize(settled, frame)
        ? panelPositionAtSameWidth(settled, frame)
        : settled.position
      : nativePanelPosition(frame);
    if (position === 0 || (scrollKey === undefined && position !== "end")) {
      return null;
    }
    return {
      body,
      position,
      fromBookmark: heldPanelPosition(position, frame),
    };
  }

  override componentDidUpdate(
    previous: PanelBodyLayoutProps,
    _state: unknown,
    snapshot: PanelBodySnapshot | null,
  ) {
    const { viewport, scrollKey, compact, visible } = this.props;
    if (
      this.tracking &&
      (!visible ||
        this.tracking.body !== viewport?.current ||
        this.tracking.scrollKey !== scrollKey ||
        previous.compact !== compact)
    ) {
      this.stopTracking();
    }
    this.observeBody(snapshot);
  }

  private observeBody(snapshot: PanelBodySnapshot | null) {
    if (this.tracking || !this.props.visible) return;
    const { viewport, scrollKey } = this.props;
    const body = viewport?.current;
    if (
      !body?.isConnected ||
      (scrollKey === undefined && snapshot?.body !== body)
    ) {
      return;
    }

    // A new observer for an explicit density change runs after host pane sizing.
    let densityMove = snapshot?.body === body ? snapshot : null;
    const observer = new ResizeObserver(() => {
      if (this.tracking !== tracking || !body.isConnected) return;
      const frame = panelBodyFrame(body);
      if (frame.width <= 0 || frame.height <= 0) return;
      const settled = tracking.settled;
      let position = nativePanelPosition(frame);
      if (densityMove) {
        position = panelPositionAfterReflow(
          body,
          frame,
          densityMove.position,
          densityMove.fromBookmark,
        );
        densityMove = null;
      } else if (settled && settled.width !== frame.width) {
        position = panelPositionAfterReflow(
          body,
          frame,
          settled.position,
          heldPanelPosition(settled.position, settled),
        );
      } else if (settled) {
        position = panelPositionAtSameWidth(settled, frame);
      }
      tracking.settled = { ...frame, top: body.scrollTop, position };
      if (scrollKey === undefined) this.stopTracking();
    });

    const onScroll = () => {
      const settled = tracking.settled;
      if (!settled) return;
      const frame = panelBodyFrame(body);
      // The browser can report a clamp before ResizeObserver sees the new width.
      if (!samePanelBodySize(settled, frame)) return;
      tracking.settled = {
        ...frame,
        position: panelPositionAtSameWidth(settled, frame),
      };
    };

    const tracking: PanelBodyTracking = {
      body,
      scrollKey,
      stop() {
        observer.disconnect();
        if (scrollKey !== undefined) {
          body.removeEventListener("scroll", onScroll);
        }
      },
    };
    this.tracking = tracking;
    if (scrollKey !== undefined) {
      body.addEventListener("scroll", onScroll, { passive: true });
    }
    observer.observe(body);
  }

  override componentWillUnmount() {
    this.stopTracking();
  }

  private stopTracking() {
    this.tracking?.stop();
    this.tracking = undefined;
  }

  override render() {
    return this.props.children;
  }
}
