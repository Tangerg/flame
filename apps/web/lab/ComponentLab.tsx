import * as stylex from "@stylexjs/stylex";
import { labStyles as styles } from "./labStyles";
import { previewStyles } from "./previewStyles";
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import {
  Button,
  FormField,
  Icon,
  ResultPager,
  resultPage,
  SearchField,
  Select,
  Switch,
  Tooltip,
  SegmentedControl,
} from "@flame/ui";
import { ArrowUpRight, Copy, Refresh, Trash } from "@flame/icons/react";
import { catalog, type StoryMatch } from "./catalog";
import type { LabEnvironment } from "./environment";
import { messages } from "./messages";
import { ObservationLog } from "./observations";
import { GalleryPreview, PreviewFrame } from "./PreviewFrame";
import { PreviewCanvas } from "./PreviewCanvas";
import {
  LAB_PATH,
  LAB_FONT_SIZES,
  previewURL,
  previewWidth,
  readSelection,
  selectStory,
  selectionSearch,
  VIEWPORTS,
  type LabSelection,
} from "./selection";
import { LAB_LEVELS, localize, matchesLevel, type LabLevel, type LabPanel } from "./story";

const GALLERY_PAGE_SIZE = 6;
const COMPARISON_GAP = 32;
const BOARD_CAPTION_HEIGHT = 36;

export function ComponentLab({
  initial,
  environment,
}: {
  initial: LabSelection;
  environment: LabEnvironment;
}) {
  const [selection, setSelection] = useState(initial);
  const [query, setQuery] = useState("");
  const [generation, setGeneration] = useState(0);
  const [notice, setNotice] = useState("");
  const [log] = useState(() => new ObservationLog());
  const entries = useSyncExternalStore(log.subscribe, log.snapshot);
  const main = useRef<HTMLElement>(null);
  const scenarioTrigger = useRef<HTMLButtonElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const currentStory = useRef<HTMLElement>(null);
  const galleryScroll = useRef<HTMLDivElement>(null);
  const handoff = useRef<Element | null>(null);
  const galleryReturn = useRef<{ context: string; top: number } | null>(null);
  const story = catalog.story(selection.storyId);
  const panel = story.panel;
  const t = (key: keyof typeof messages) => localize(messages[key], selection.locale);
  const { theme, locale, motion, fontSize, level } = selection;
  const filtered = catalog.search(panel, level, query, locale);
  const inspecting = selection.mode === "inspect";
  const index = filtered.findIndex((entry) => entry.story === story);
  const gallery = resultPage({
    items: filtered,
    size: GALLERY_PAGE_SIZE,
    page: Math.floor(Math.max(0, index) / GALLERY_PAGE_SIZE),
    locale,
    first: main,
    onPageChange(page) {
      setSelection(selectStory(selection, filtered[page * GALLERY_PAGE_SIZE]!));
    },
  });
  const galleryContext = `${panel}\n${level}\n${query}\n${gallery.page}`;
  const galleryTitle = panel === "business" ? t(panel) : t(`${level}Components`);
  const width = previewWidth(story, selection.viewport);
  const opposite = selection.theme === "light" ? "dark" : "light";

  useEffect(() => {
    window.history.replaceState(null, "", `${LAB_PATH}?${selectionSearch(selection, catalog)}`);
  }, [selection]);

  useEffect(() => {
    const restore = () => setSelection(readSelection(window.location.search, catalog));
    window.addEventListener("popstate", restore);
    return () => window.removeEventListener("popstate", restore);
  }, []);

  useEffect(() => {
    void environment
      .update({ theme, locale, motion, fontSize })
      .catch((error: unknown) => setNotice(String(error)));
  }, [environment, theme, locale, motion, fontSize]);

  useLayoutEffect(() => {
    if (inspecting && !query) currentStory.current?.scrollIntoView({ block: "nearest" });
  }, [inspecting, query, story.id, level, locale]);

  useLayoutEffect(() => {
    if (galleryReturn.current?.context !== galleryContext) galleryReturn.current = null;
    const node = galleryScroll.current;
    if (!node) return;
    node.scrollTop = galleryReturn.current?.top ?? 0;
    galleryReturn.current = null;
  }, [inspecting, galleryContext]);

  useLayoutEffect(() => {
    const opener = handoff.current;
    handoff.current = null;
    if (!opener) return;
    const focused = document.activeElement;
    if (focused !== opener && focused !== null && focused !== document.body) return;
    main.current?.focus({ preventScroll: true });
    heading.current?.scrollIntoView({ block: "nearest" });
  }, [inspecting, galleryContext]);

  function rememberGallery() {
    const node = galleryScroll.current;
    if (node) galleryReturn.current = { context: galleryContext, top: node.scrollTop };
  }

  function choose(next: StoryMatch, opener?: Element) {
    rememberGallery();
    handoff.current = opener ?? null;
    setSelection((previous) => ({ ...selectStory(previous, next), mode: "inspect" }));
    setNotice("");
  }

  function chooseScenario(fixture: string, state: string) {
    const next = catalog.stories.find(
      (candidate) =>
        candidate.kind === "fixture" &&
        candidate.variants.some(
          ({ id, target }) => target.fixture === fixture && target.state === state && id === state,
        ),
    );
    if (!next) return;
    // The link that initiated this change disappears with the old preview.
    const opener = inspecting ? undefined : (document.activeElement ?? undefined);
    scenarioTrigger.current?.focus();
    choose({ story: next, variantId: state }, opener);
  }

  function choosePanel(next: LabPanel) {
    galleryReturn.current = null;
    setSelection({
      ...selectStory(selection, { story: catalog.first(next, "all") }),
      mode: "gallery",
    });
    setQuery("");
    setNotice("");
  }

  function filter(next: LabLevel, search: string) {
    setQuery(search);
    setNotice("");
    if (inspecting && matchesLevel(story, next)) {
      if (level !== next) setSelection({ ...selection, level: next });
      return;
    }
    const first = catalog.search(panel, next, search, locale)[0] ?? {
      story: catalog.first(panel, next),
    };
    setSelection({ ...selectStory(selection, first), level: next, mode: "gallery" });
  }

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(
        new URL(`${LAB_PATH}?${selectionSearch(selection, catalog)}`, window.location.origin).href,
      );
      setNotice(t("copied"));
    } catch {
      setNotice(t("clipboardFailed"));
    }
  }

  const sourceURL = `https://github.com/Tangerg/flame/blob/main/${story.source}`;
  const independentURL = previewURL(story, selection, `standalone:${story.id}`);
  const time = new Intl.DateTimeFormat(selection.locale, {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });

  return (
    <div data-lab-shell {...stylex.props(styles.shell, inspecting && styles.inspectShell)}>
      <a href="#lab-main" {...stylex.props(styles.skipLink)}>
        {t("skipToPreview")}
      </a>
      <header {...stylex.props(styles.header)}>
        <div {...stylex.props(styles.headerStart)}>
          <a href={LAB_PATH} {...stylex.props(styles.brand)} aria-label={`Flame ${t("title")}`}>
            <strong>Flame</strong>
            <span {...stylex.props(styles.brandSubtitle)}>{t("title")}</span>
          </a>
          <SegmentedControl
            aria-label={t("catalog")}
            value={panel}
            size="sm"
            onValueChange={choosePanel}
            options={[
              { value: "foundation", label: t("foundation") },
              { value: "business", label: t("business") },
            ]}
          />
        </div>
        <div {...stylex.props(styles.headerActions)}>
          <SegmentedControl
            aria-label={t("theme")}
            value={selection.theme}
            onValueChange={(theme) => setSelection((previous) => ({ ...previous, theme }))}
            options={[
              { value: "light", label: t("light") },
              { value: "dark", label: t("dark") },
            ]}
          />
          <Select
            aria-label={t("language")}
            value={selection.locale}
            onValueChange={(locale) => {
              if (locale === "zh-CN" || locale === "en") {
                setSelection((previous) => ({ ...previous, locale }));
              }
            }}
            options={[
              { value: "zh-CN", label: t("chinese") },
              { value: "en", label: t("english") },
            ]}
          />
          <Button
            variant="ghost"
            size="sm"
            aria-label={t("copyLink")}
            onClick={() => void copyLink()}
          >
            <Icon glyph={Copy} size="sm" aria-hidden="true" />
            <span {...stylex.props(styles.copyLabel)}>{t("copyLink")}</span>
          </Button>
        </div>
      </header>

      <aside {...stylex.props(styles.sidebar)} aria-label={t("catalog")}>
        {panel === "foundation" && (
          <SegmentedControl
            aria-label={t("level")}
            value={level}
            size="sm"
            fullWidth
            onValueChange={(next) => filter(next, query)}
            options={LAB_LEVELS.map((value) => ({ value, label: t(value) }))}
          />
        )}
        <SearchField
          aria-label={t("search")}
          placeholder={t("searchPlaceholder")}
          clearLabel={t("clearSearch")}
          value={query}
          onValueChange={(value) => filter(level, value)}
        />
        <div {...stylex.props(styles.compactCatalog)}>
          <Select
            aria-label={t("catalog")}
            placeholder={filtered.length ? t("catalog") : t("noResults")}
            disabled={!filtered.length}
            value={index >= 0 ? story.id : null}
            onValueChange={(id) => {
              const match = filtered.find((entry) => entry.story.id === id);
              if (match) choose(match);
            }}
            options={filtered.map(({ story: entry }) => ({
              value: entry.id,
              label: localize(entry.title, selection.locale),
            }))}
          />
        </div>
        <nav {...stylex.props(styles.storyList)} aria-label={t("catalog")}>
          {filtered.map((match, index) => {
            const entry = match.story;
            const group = localize(entry.group, selection.locale);
            const precedingGroup =
              index > 0 ? localize(filtered[index - 1]!.story.group, selection.locale) : null;
            return (
              <div key={entry.id}>
                {group !== precedingGroup && (
                  <h3 {...stylex.props(styles.groupLabel, index === 0 && styles.firstGroupLabel)}>
                    {group}
                  </h3>
                )}
                <Button
                  ref={story.id === entry.id ? currentStory : undefined}
                  aria-current={story.id === entry.id ? "true" : undefined}
                  onClick={() => choose(match)}
                  variant="ghost"
                  {...stylex.props([
                    styles.storyLink,
                    story.id === entry.id && styles.storySelected,
                  ])}
                >
                  <span {...stylex.props(styles.storyTitle)}>
                    {localize(entry.title, selection.locale)}
                  </span>
                </Button>
              </div>
            );
          })}
          {filtered.length === 0 && <p {...stylex.props(styles.muted)}>{t("noResults")}</p>}
        </nav>
      </aside>

      <main
        id="lab-main"
        ref={main}
        tabIndex={-1}
        data-focus-inset=""
        aria-labelledby="lab-view-title"
        {...stylex.props(styles.main)}
      >
        <div {...stylex.props(styles.mainHeading)}>
          <h1 id="lab-view-title" ref={heading} {...stylex.props(styles.heading)}>
            {inspecting ? (
              localize(story.title, locale)
            ) : (
              <>
                {galleryTitle} <span {...stylex.props(styles.count)}>{filtered.length}</span>
              </>
            )}
          </h1>
          <SegmentedControl
            aria-label={t("viewMode")}
            value={selection.mode}
            disabled={!inspecting && !filtered.length}
            onValueChange={(mode) => {
              if (mode === "inspect") rememberGallery();
              const target =
                index < 0 && filtered[0] ? selectStory(selection, filtered[0]) : selection;
              setSelection({ ...target, mode });
            }}
            options={[
              { value: "gallery", label: t("gallery") },
              { value: "inspect", label: t("inspect") },
            ]}
          />
        </div>
        {selection.mode === "gallery" ? (
          <div ref={galleryScroll} {...stylex.props(styles.galleryScroll)}>
            <div {...stylex.props(styles.gallery)}>
              {gallery.items.map((match) => {
                const entry = match.story;
                const previewSelection =
                  entry.id === story.id ? selection : selectStory(selection, match);
                return (
                  <article
                    {...stylex.props(styles.card)}
                    key={entry.id}
                    data-selected={entry.id === story.id || undefined}
                  >
                    <div {...stylex.props(styles.cardHeading)}>
                      <div>
                        <h2 {...stylex.props(styles.cardTitle)}>
                          {localize(entry.title, selection.locale)}
                        </h2>
                      </div>
                      <Tooltip>
                        <Button
                          aria-label={`${t("select")} · ${localize(entry.title, selection.locale)}`}
                          onClick={(event) =>
                            choose(
                              { story: entry, variantId: previewSelection.variantId },
                              event.currentTarget,
                            )
                          }
                          variant="ghost"
                          isIconOnly
                          size="md"
                        >
                          <Icon glyph={ArrowUpRight} size="md" />
                        </Button>
                        <Tooltip.Content>{`${t("select")} · ${localize(entry.title, selection.locale)}`}</Tooltip.Content>
                      </Tooltip>
                    </div>
                    <GalleryPreview
                      onScenario={chooseScenario}
                      story={entry}
                      selection={previewSelection}
                      width={entry.width}
                      generation={generation}
                      log={log}
                    />
                  </article>
                );
              })}
            </div>
            {filtered.length === 0 && (
              <div {...stylex.props(styles.empty)}>
                <h2 {...stylex.props(styles.emptyHeading)}>{t("noResults")}</h2>
                <p {...stylex.props(styles.muted)}>{t("noResultsHint")}</p>
              </div>
            )}
            {(gallery.controls.previous || gallery.controls.next) && (
              <div {...stylex.props(styles.pagination)}>
                <ResultPager
                  label={t("pagination")}
                  labels={{ previous: t("previous"), next: t("next") }}
                  {...gallery.controls}
                />
              </div>
            )}
          </div>
        ) : (
          <PreviewCanvas
            key={panel}
            panel={panel}
            locale={selection.locale}
            content={{
              width: selection.compare ? width * 2 + COMPARISON_GAP : width,
              height: story.height + BOARD_CAPTION_HEIGHT,
            }}
          >
            <div {...stylex.props(previewStyles.boards)} style={{ gap: COMPARISON_GAP }}>
              <section
                data-lab-board
                {...stylex.props(previewStyles.board)}
                aria-label={t(selection.theme)}
              >
                <div
                  {...stylex.props(previewStyles.boardCaption)}
                  style={{ height: BOARD_CAPTION_HEIGHT }}
                >
                  {width} × {story.height}
                  <span {...stylex.props(previewStyles.boardTheme)}>{t(selection.theme)}</span>
                </div>
                <PreviewFrame
                  onScenario={chooseScenario}
                  story={story}
                  selection={selection}
                  width={width}
                  generation={generation}
                  log={log}
                />
              </section>
              {selection.compare && (
                <section
                  data-lab-board
                  {...stylex.props(previewStyles.board)}
                  aria-label={t(opposite)}
                >
                  <div
                    {...stylex.props(previewStyles.boardCaption)}
                    style={{ height: BOARD_CAPTION_HEIGHT }}
                  >
                    {width} × {story.height}
                    <span {...stylex.props(previewStyles.boardTheme)}>{t(opposite)}</span>
                  </div>
                  <PreviewFrame
                    onScenario={chooseScenario}
                    story={story}
                    selection={{ ...selection, theme: opposite }}
                    width={width}
                    generation={generation}
                    log={log}
                  />
                </section>
              )}
            </div>
          </PreviewCanvas>
        )}
      </main>

      {inspecting && (
        <aside {...stylex.props(styles.inspector)} aria-label={t("input")}>
          <section {...stylex.props(styles.inspectorSection)}>
            <div {...stylex.props(styles.sectionHeading)}>
              <h2 {...stylex.props(styles.inspectorHeading, styles.sectionTitle)}>{t("input")}</h2>
              <Tooltip>
                <Button
                  aria-label={t("resetPreview")}
                  onClick={() => setGeneration((value) => value + 1)}
                  variant="ghost"
                  isIconOnly
                  size="md"
                >
                  <Icon glyph={Refresh} size="md" />
                </Button>
                <Tooltip.Content>{t("resetPreview")}</Tooltip.Content>
              </Tooltip>
            </div>
            <FormField label={t("variants")}>
              <Select
                ref={scenarioTrigger}
                value={selection.variantId}
                onValueChange={(variantId) => {
                  if (
                    variantId !== null &&
                    story.variants.some((variant) => variant.id === variantId)
                  ) {
                    setSelection((previous) => ({ ...previous, variantId, mode: "inspect" }));
                  }
                }}
                options={story.variants.map((variant) => ({
                  value: variant.id,
                  label: localize(variant.title, selection.locale),
                }))}
              />
            </FormField>
            <FormField label={t("viewport")}>
              <Select
                value={selection.viewport}
                onValueChange={(value) => {
                  const viewport = VIEWPORTS.find(({ id }) => id === value)?.id;
                  if (viewport) {
                    setSelection((previous) => ({ ...previous, viewport, mode: "inspect" }));
                  }
                }}
                options={VIEWPORTS.map(({ id }) => ({ value: id, label: t(id) }))}
              />
            </FormField>
            <FormField label={t("fontSize")}>
              <Select
                value={String(selection.fontSize)}
                onValueChange={(value) => {
                  if (value && LAB_FONT_SIZES.includes(Number(value))) {
                    setSelection((previous) => ({ ...previous, fontSize: Number(value) }));
                  }
                }}
                options={LAB_FONT_SIZES.map((size) => ({
                  value: String(size),
                  label: `${size} px`,
                }))}
              />
            </FormField>
            <FormField label={t("motion")}>
              <Select
                value={selection.motion}
                onValueChange={(motion) => {
                  if (motion === "off" || motion === "full") {
                    setSelection((previous) => ({ ...previous, motion }));
                  }
                }}
                options={[
                  { value: "off", label: t("motionOff") },
                  { value: "full", label: t("motionFull") },
                ]}
              />
            </FormField>
            <label {...stylex.props(styles.toggleRow)}>
              <span>{t("compare")}</span>
              <Switch
                aria-label={t("compare")}
                checked={selection.compare}
                onCheckedChange={(compare) =>
                  setSelection((previous) => ({ ...previous, compare, mode: "inspect" }))
                }
              />
            </label>
            <a
              {...stylex.props(styles.textLink)}
              href={independentURL}
              target="_blank"
              rel="noreferrer"
            >
              {t("openPreview")}
              <Icon glyph={ArrowUpRight} size="sm" aria-hidden="true" />
            </a>
          </section>
          <section data-lab-source {...stylex.props(styles.inspectorSection, styles.source)}>
            <a
              {...stylex.props(styles.sourceLink)}
              href={sourceURL}
              target="_blank"
              rel="noreferrer"
              title={story.source}
            >
              {t("openSource")}
              <Icon glyph={ArrowUpRight} size="sm" aria-hidden="true" />
            </a>
          </section>
          <section {...stylex.props(styles.observations)}>
            <div {...stylex.props(styles.sectionHeading)}>
              <h2 {...stylex.props(styles.inspectorHeading, styles.sectionTitle)}>
                {t("observations")}
                <span {...stylex.props(styles.count)}>{entries.length}</span>
              </h2>
              <Tooltip>
                <Button
                  aria-label={t("clearEvents")}
                  disabled={!entries.length}
                  focusableWhenDisabled
                  onClick={() => log.clear()}
                  variant="ghost"
                  isIconOnly
                  size="md"
                >
                  <Icon glyph={Trash} size="md" />
                </Button>
                <Tooltip.Content>{t("clearEvents")}</Tooltip.Content>
              </Tooltip>
            </div>
            {!entries.length && <p {...stylex.props(styles.noEvents)}>{t("noEvents")}</p>}
            <ol {...stylex.props(styles.events)} aria-label={t("observations")}>
              {[...entries].reverse().map((entry) => (
                <li {...stylex.props(styles.event)} key={entry.sequence} data-kind={entry.kind}>
                  <div {...stylex.props(styles.eventMeta)}>
                    <span>{entry.instanceId.split(":")[0]}</span>
                    <time>{time.format(entry.receivedAt)}</time>
                  </div>
                  <strong
                    {...stylex.props(styles.eventName, entry.kind === "error" && styles.errorInk)}
                  >
                    {entry.name}
                  </strong>
                  {entry.detail && <pre {...stylex.props(styles.eventDetail)}>{entry.detail}</pre>}
                </li>
              ))}
            </ol>
          </section>
        </aside>
      )}
      <div {...stylex.props(styles.notice, !notice && styles.noNotice)} role="status">
        {notice}
        {notice && (
          <Button variant="ghost" size="sm" aria-label={t("dismiss")} onClick={() => setNotice("")}>
            ×
          </Button>
        )}
      </div>
    </div>
  );
}
