import * as stylex from "@stylexjs/stylex";
import { EmptyState, SearchOverlay } from "@flame/ui";
import { color, space, type } from "@flame/ui/tokens.stylex";
import { useHotkeys } from "@tanstack/react-hotkeys";
import { useEffect, useMemo, useState } from "react";
import { addressURL, readAddress, type LabAddress } from "../address";
import { catalog } from "../catalog";
import type { LabEnvironment } from "../environment";
import { messages } from "../messages";
import { localize } from "../story";
import { ComponentPage } from "./ComponentPage";
import { PageLink, useHref, visit } from "./navigation";
import { Overview } from "./Overview";
import { pageStyles } from "./pageStyles";
import { ScenePage } from "./ScenePage";
import { SEARCH_KEYS, Sidebar } from "./Sidebar";

const styles = stylex.create({
  shell: {
    minHeight: "100dvh",
    paddingInlineStart: "var(--site-sidebar)",
    backgroundColor: "var(--background)",
    "--site-sidebar": "276px",
  },
  skip: {
    position: "fixed",
    insetBlockStart: space.s3,
    insetInlineStart: space.s3,
    zIndex: 1,
    paddingBlock: space.s2,
    paddingInline: space.s3,
    backgroundColor: "var(--background)",
    opacity: { default: 0, ":focus": 1 },
    pointerEvents: { default: "none", ":focus": "auto" },
  },
  main: {
    paddingBlockStart: space.s14,
    paddingBlockEnd: space.s24,
    paddingInline: space.s14,
    outline: "none",
  },
  result: { display: "flex", flex: 1, minWidth: 0, alignItems: "baseline", gap: space.s2 },
  identifier: { color: color.muted },
  place: { marginInlineStart: "auto", color: color.muted, whiteSpace: "nowrap" },
});

function Search({
  address,
  open,
  onOpenChange,
}: {
  address: LabAddress;
  open: boolean;
  onOpenChange(open: boolean): void;
}) {
  const { locale } = address;
  return (
    <SearchOverlay
      open={open}
      onOpenChange={onOpenChange}
      label={localize(messages.search, locale)}
      placeholder={localize(messages.searchPlaceholder, locale)}
      empty={<EmptyState size="compact" title={localize(messages.noResults, locale)} />}
      options={(query) =>
        catalog.search(query, locale).map(({ story, variant }) => ({
          key: story.id,
          children: (
            <span {...stylex.props(styles.result)}>
              <span>{localize(story.title, locale)}</span>
              {locale !== "en" && story.kind !== "scene" && (
                <span {...stylex.props(styles.identifier, type.uiSm)}>{story.title.en}</span>
              )}
              <span {...stylex.props(styles.place, type.uiSm)}>
                {localize(variant?.title ?? story.group, locale)}
              </span>
            </span>
          ),
          onSelect: () =>
            visit(addressURL({ ...address, storyId: story.id, variantId: variant?.id ?? null })),
        }))
      }
    />
  );
}

function Page({ address }: { address: LabAddress }) {
  const { storyId, locale } = address;
  if (storyId === null) return <Overview address={address} />;
  const story = catalog.find(storyId);
  if (!story) {
    return (
      <EmptyState
        title={localize(messages.unknown, locale)}
        action={
          <PageLink href={addressURL({ ...address, storyId: null, variantId: null })}>
            {localize(messages.backToAll, locale)}
          </PageLink>
        }
      />
    );
  }
  return story.kind === "scene" ? (
    <ScenePage story={story} address={address} />
  ) : (
    <ComponentPage story={story} address={address} />
  );
}

export function Showcase({ environment }: { environment: LabEnvironment }) {
  const href = useHref();
  const address = useMemo(() => readAddress(new URL(href)), [href]);
  const { theme, locale, motion, fontSize, storyId } = address;
  const [searching, setSearching] = useState(false);
  const story = storyId === null ? undefined : catalog.find(storyId);
  const title = localize(story?.title ?? messages.title, locale);

  useEffect(() => {
    void environment.update({ theme, locale, motion, fontSize });
  }, [environment, theme, locale, motion, fontSize]);
  useEffect(() => {
    document.title = `${title} · Flame`;
    document.documentElement.lang = locale;
  }, [title, locale]);
  useHotkeys([{ hotkey: SEARCH_KEYS, callback: () => setSearching(true) }]);

  return (
    <div {...stylex.props(styles.shell)}>
      <a href="#content" {...stylex.props(styles.skip)}>
        {localize(messages.skip, locale)}
      </a>
      <Sidebar address={address} onSearch={() => setSearching(true)} />
      <main id="content" tabIndex={-1} {...stylex.props(styles.main)}>
        <div key={storyId} {...stylex.props(pageStyles.page)}>
          <Page address={address} />
        </div>
      </main>
      <Search address={address} open={searching} onOpenChange={setSearching} />
    </div>
  );
}
