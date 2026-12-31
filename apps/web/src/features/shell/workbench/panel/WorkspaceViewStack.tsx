import * as stylex from "@stylexjs/stylex";
import { useEffectEvent, useId, useLayoutEffect, useRef, useState } from "react";
import {
  EmptyState,
  focusBar,
  handoffFocus,
  PanelHost,
  ViewLauncher,
  vocab,
  type ViewGroup,
} from "@flame/ui";
import { layout, motion } from "@flame/ui/tokens.stylex";
import { plane } from "@/ui/agent/planes";
import { ContentVisibility } from "@/ui/index";
import { useWorkspace } from "@/features/workspace/public/workspace";
import {
  FileBrowserContext,
  FileReaderViewContext,
  WorkspaceFolderContext,
  fileBrowserCompanionAttribute,
  type FileBrowserControls,
  type WorkspaceFolderVisit,
} from "@/features/workspace/public/fileBrowser";
import { type InstalledViewIssue, useInstalledViewsKnown } from "@/features/plugins/public/views";
import { dockViewMarker, WORKSPACE_DOCK_LAUNCHER } from "@/features/workspace/public/navigation";
import { WorkspaceViewBody } from "./WorkspaceViewBody";
import { useT } from "@/lib/i18n/index";
import { useHeld } from "@/lib/useHeld";
import {
  isFileBrowser,
  soleFileBrowser,
  type WorkspaceViewSpec,
} from "@/features/workspace/public/views";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";
import type { InspectionFocus } from "./workspacePresentation";
import { paneStyles } from "./ConversationPane";

// Below this the lines beside the tree get too short to read.
const FILE_SPLIT_MIN_WIDTH = 560;
// The first few views on offer make way for the whole list. After this they are better than none.
const ALL_OFFERED_WITHIN_MS = 800;
const styles = stylex.create({
  // The columns move and the tree stays, so a file slides over it and off it again.
  stack: {
    "--tree-width": "13rem",
    display: "grid",
    gridTemplateColumns: "0px minmax(0, 1fr)",
    gridTemplateRows: "minmax(0, 1fr)",
    containerType: "inline-size",
    transitionProperty: "grid-template-columns",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  mainStack: { "--tree-width": "15rem" },
  browserOpen: { gridTemplateColumns: "var(--tree-width) minmax(0, 1fr)" },
  browsing: { gridTemplateColumns: "100% minmax(0, 1fr)", transitionProperty: "none" },
  // WebKit resets the reader's scroll offset if the overlay switches to in-flow layout.
  treeColumn: {
    gridColumn: "1 / 2",
    gridRow: "1 / 2",
    minWidth: "var(--tree-width)",
    transitionProperty: "visibility",
    transitionDuration: motion.med,
  },
  readerColumn: {
    gridColumn: "2 / 3",
    gridRow: "1 / 2",
    minWidth: "calc(100cqi - var(--tree-width))",
  },
  // What the Dock shows stays in sight while the Dock fades.
  leaving: { transitionProperty: "visibility", transitionDuration: motion.fast },
  empty: { padding: layout.compactGutter },
});

function ExpiredFolder() {
  const t = useT();
  return (
    <div {...stylex.props(styles.empty)}>
      <EmptyState align="start" title={t("workspace.view.folderExpired")} />
    </div>
  );
}

export function WorkspaceViewStack({
  presentation,
  tabbed,
  shown,
  presentedViewId,
  addressable,
  mountedViewIds,
  mainViewRef,
  launcherRef,
  presentationRef,
  offers,
  viewsById,
  fileViewIds,
  viewTitle,
  issues,
  folderVisit,
}: {
  presentation: "main" | "dock";
  /** The Dock's tabs head the view, so the view answers to its tab. */
  tabbed: boolean;
  shown: boolean;
  presentedViewId: string | null;
  addressable: boolean;
  mountedViewIds: ReadonlySet<string>;
  mainViewRef?: InspectionFocus["mainViewRef"];
  launcherRef: InspectionFocus["launcherRef"];
  presentationRef: InspectionFocus["presentationRef"];
  offers: readonly ViewGroup[];
  viewsById: ReadonlyMap<string, WorkspaceViewSpec>;
  fileViewIds: ReadonlySet<string>;
  viewTitle: (id: string) => string;
  issues: ReadonlyMap<string, InstalledViewIssue>;
  folderVisit: WorkspaceFolderVisit | "expired" | null;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const allOffered = useInstalledViewsKnown();
  const overdue = useHeld(!allOffered, ALL_OFFERED_WITHIN_MS);
  const main = presentation === "main";
  const mainViewId = main ? presentedViewId : null;
  const scopedFolder = folderVisit !== "expired" && main ? folderVisit : null;
  const expiredFolder = main && folderVisit === "expired";
  const preferredBrowserId = scopedFolder?.browserId;
  const browserViewId = preferredBrowserId
    ? isFileBrowser(viewsById.get(preferredBrowserId))
      ? preferredBrowserId
      : undefined
    : soleFileBrowser(viewsById.values())?.id;
  const readingFile =
    browserViewId !== undefined &&
    shown &&
    presentedViewId !== null &&
    fileViewIds.has(presentedViewId) &&
    !expiredFolder;
  const stack = useRef<HTMLDivElement>(null);
  const browser = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const browserRegion = useId();
  const [splitFit, setSplitFit] = useState<{ presentation: typeof presentation; fits: boolean }>();
  // The tree stays beside a file that was opened from it. Otherwise it is as the reader left it.
  const [browserOpen, setBrowserOpen] = useState(false);
  const [lastViewId, setLastViewId] = useState(presentedViewId);
  if (lastViewId !== presentedViewId) {
    setLastViewId(presentedViewId);
    if (readingFile && lastViewId === browserViewId) setBrowserOpen(true);
  }
  // A full-pane measurement must not squeeze the reader into two columns during a Dock handoff.
  const fitsFileSplit = splitFit?.presentation === presentation && splitFit.fits;
  const inColumns = readingFile && fitsFileSplit;
  const split = inColumns && browserOpen;
  const browsing = shown && presentedViewId !== null && presentedViewId === browserViewId;

  const measured = useEffectEvent((element: HTMLElement) => {
    const fits = element.clientWidth >= FILE_SPLIT_MIN_WIDTH;
    const focused = element.ownerDocument.activeElement;
    if (
      readingFile &&
      !fits &&
      (browser.current?.contains(focused) || focused === trigger.current)
    ) {
      presentationRef.current?.focus({ preventScroll: true });
    }
    setSplitFit((previous) =>
      previous?.presentation === presentation && previous.fits === fits
        ? previous
        : { presentation, fits },
    );
  });
  useLayoutEffect(() => {
    const element = stack.current;
    if (!element || !shown) return;
    // A layout effect can still see the outgoing pane's width during the handoff.
    const observer = new ResizeObserver(() => measured(element));
    observer.observe(element);
    return () => observer.disconnect();
  }, [presentation, shown]);

  const fileBrowser: FileBrowserControls | null =
    readingFile && browserViewId
      ? {
          viewId: browserViewId,
          disclosure: fitsFileSplit ? { expanded: split, controls: browserRegion } : undefined,
          trigger,
          activate(origin) {
            if (fitsFileSplit) {
              if (browser.current?.contains(origin.ownerDocument.activeElement)) {
                origin.focus({ preventScroll: true });
              }
              setBrowserOpen((open) => !open);
            } else {
              workspace.navigation.openView(browserViewId, {
                origin,
                placement: presentation,
                target: scopedFolder?.id,
              });
            }
          },
        }
      : null;
  const retainBrowser =
    browserViewId !== undefined &&
    (mountedViewIds.has(browserViewId) || [...fileViewIds].some((id) => mountedViewIds.has(id)));
  const viewIds = [
    ...(retainBrowser ? [browserViewId] : []),
    ...[...mountedViewIds].filter((id) => id !== browserViewId).sort(),
  ];

  return (
    <div
      ref={stack}
      {...stylex.props(
        sh.anchor,
        plane.work,
        focusBar.surface,
        styles.stack,
        main && styles.mainStack,
        fitsFileSplit && browserOpen && styles.browserOpen,
        browsing && styles.browsing,
      )}
    >
      {presentedViewId === WORKSPACE_DOCK_LAUNCHER && (
        <div
          ref={main ? mainViewRef : undefined}
          tabIndex={main ? -1 : undefined}
          data-focus-inset=""
          {...stylex.props(sh.overlay, focusBar.pane)}
        >
          <ViewLauncher
            ref={launcherRef}
            label={t("dock.action.add")}
            moreLabel={t("common.more")}
            groups={allOffered || overdue ? offers : []}
            onOpen={workspace.navigation.addDockView}
          />
        </div>
      )}
      {/* Moving retained readers with the tab strip can reset their WebKit scroll positions. */}
      {viewIds.map((viewId) => {
        const isBrowser = viewId === browserViewId;
        const companion = split && isBrowser;
        const folderAtView =
          viewId === scopedFolder?.browserId || viewId === "file" ? scopedFolder : null;
        const visible = companion || (viewId === presentedViewId && shown);
        const file = fileViewIds.has(viewId);
        const title = viewTitle(viewId);
        return (
          <div
            key={viewId}
            ref={isBrowser ? browser : undefined}
            id={isBrowser ? browserRegion : undefined}
            inert={!visible}
            aria-hidden={!visible || undefined}
            {...dockViewMarker(addressable ? viewId : undefined)}
            {...(companion ? { [fileBrowserCompanionAttribute]: "" } : {})}
            {...stylex.props(
              sh.overlay,
              focusBar.surface,
              inColumns && isBrowser && styles.treeColumn,
              inColumns && file && visible && [styles.readerColumn, vocab.ground],
              !visible && paneStyles.inactiveView,
              !shown && styles.leaving,
            )}
          >
            <ContentVisibility visible={visible} fallbackFocus={presentationRef}>
              <PanelHost density={main && !companion ? "page" : "compact"}>
                <FileBrowserContext value={file && visible ? fileBrowser : null}>
                  <WorkspaceFolderContext value={folderAtView}>
                    <FileReaderViewContext value={viewId}>
                      <WorkspaceViewBody
                        ref={viewId === mainViewId ? mainViewRef : undefined}
                        viewId={viewId}
                        component={
                          expiredFolder && viewId === mainViewId
                            ? ExpiredFolder
                            : viewsById.get(viewId)?.component
                        }
                        title={title}
                        issue={issues.get(viewId)}
                        presentation={companion ? "companion" : tabbed ? "dock" : presentation}
                        onClose={(origin) => {
                          const navigation = workspace.navigation;
                          handoffFocus(origin, presentationRef.current);
                          if (navigation.activeViewId() === viewId) navigation.closeView(viewId);
                          if (
                            folderAtView === null &&
                            navigation.dock().tabs.some((tab) => tab.viewId === viewId)
                          ) {
                            navigation.closeDockView(viewId);
                          }
                        }}
                      />
                    </FileReaderViewContext>
                  </WorkspaceFolderContext>
                </FileBrowserContext>
              </PanelHost>
            </ContentVisibility>
          </div>
        );
      })}
    </div>
  );
}
