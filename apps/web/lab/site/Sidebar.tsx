import * as stylex from "@stylexjs/stylex";
import {
  Button,
  HoverTrack,
  Icon,
  NavRow,
  Popover,
  ScrollShadow,
  SegmentedControl,
  SettingChoice,
  SettingSwitch,
  shortcutLabel,
  Tooltip,
} from "@flame/ui";
import {
  Component as ComponentIcon,
  Moon,
  Search,
  SlidersHorizontal,
  Sun,
} from "@flame/icons/react";
import { color, space, type, weight } from "@flame/ui/tokens.stylex";
import { useLayoutEffect, useRef } from "react";
import { useScheme } from "@/lib/appearance";
import { addressURL, LAB_FONT_SIZES, type LabAddress } from "../address";
import { catalog } from "../catalog";
import { messages } from "../messages";
import { LAB_KINDS, localize, type LabShelf } from "../story";
import { amend, follow, PageLink } from "./navigation";

export const SEARCH_KEYS = "Mod+K";

const styles = stylex.create({
  sidebar: {
    position: "fixed",
    insetBlock: 0,
    insetInlineStart: 0,
    display: "flex",
    flexDirection: "column",
    width: "var(--site-sidebar)",
    paddingBlockStart: space.s4,
    paddingInline: space.s3,
    "--density-row-height": "30px",
  },
  top: {
    display: "flex",
    alignItems: "center",
    gap: space.s0_5,
    marginBlockEnd: space.s3,
    paddingInlineStart: space.s2,
  },
  brand: { flex: 1, fontSize: 16, fontWeight: weight.semibold, letterSpacing: "-0.01em" },
  display: { display: "grid", gap: space.s4, width: 232 },
  shelf: { marginBlock: space.s3 },
  list: { flex: 1, minHeight: 0, paddingBlockEnd: space.s10, scrollPaddingBlock: 40 },
  group: { marginBlockStart: { default: space.s5, ":first-child": 0 } },
  label: { paddingInline: space.s2, paddingBlock: space.s1_5, color: color.muted },
});

function ThemeButton({ address }: { address: LabAddress }) {
  const dark = useScheme() === "dark";
  const label = localize(dark ? messages.toLight : messages.toDark, address.locale);
  function change() {
    const wanted = dark ? "light" : "dark";
    const system = window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    amend(addressURL({ ...address, theme: wanted === system ? "system" : wanted }));
  }
  return (
    <Tooltip.Button isIconOnly size="sm" variant="ghost" aria-label={label} onClick={change}>
      <Icon glyph={dark ? Sun : Moon} />
    </Tooltip.Button>
  );
}

function DisplayButton({ address }: { address: LabAddress }) {
  const t = (key: keyof typeof messages) => localize(messages[key], address.locale);
  const change = (next: Partial<LabAddress>) => amend(addressURL({ ...address, ...next }));
  return (
    <Popover>
      <Button isIconOnly size="sm" variant="ghost" aria-label={t("display")}>
        <Icon glyph={SlidersHorizontal} />
      </Button>
      <Popover.Content placement="bottom end" aria-label={t("display")}>
        <Popover.Dialog>
          <div {...stylex.props(styles.display)}>
            <SettingChoice
              segmented
              label={t("language")}
              value={address.locale}
              onValueChange={(locale) => change({ locale })}
              options={[
                { value: "zh-CN", label: "中文" },
                { value: "en", label: "English" },
              ]}
            />
            <SettingChoice
              label={t("fontSize")}
              value={address.fontSize}
              onValueChange={(fontSize) => change({ fontSize })}
              options={LAB_FONT_SIZES.map((size) => ({ value: size, label: `${size} px` }))}
            />
            <SettingSwitch
              label={t("motion")}
              checked={address.motion === "full"}
              onCheckedChange={(on) => change({ motion: on ? "full" : "off" })}
            />
          </div>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}

export function Sidebar({ address, onSearch }: { address: LabAddress; onSearch(): void }) {
  const { locale, shelf, storyId } = address;
  const list = useRef<HTMLDivElement>(null);
  const t = (key: keyof typeof messages) => localize(messages[key], locale);
  const home = addressURL({ ...address, storyId: null, variantId: null });

  useLayoutEffect(() => {
    const row = list.current?.querySelector("[aria-current]");
    if (!row) return;
    const room = list.current!.getBoundingClientRect();
    const { top, bottom } = row.getBoundingClientRect();
    const inView = top >= room.top && bottom <= room.bottom;
    row.scrollIntoView({ block: inView ? "nearest" : "center" });
  }, [storyId, shelf]);

  return (
    <aside {...stylex.props(styles.sidebar)}>
      <div {...stylex.props(styles.top)}>
        <PageLink href={home} {...stylex.props(styles.brand)}>
          Flame
        </PageLink>
        <ThemeButton address={address} />
        <DisplayButton address={address} />
      </div>
      <NavRow icon={Search} note={shortcutLabel(SEARCH_KEYS)} onClick={onSearch}>
        {t("search")}
      </NavRow>
      <NavRow
        icon={ComponentIcon}
        active={!storyId}
        aria-current={storyId ? undefined : "page"}
        nativeButton={false}
        render={<a role="link" href={home} />}
        onClick={(event) => follow(event, home)}
      >
        {t("title")}
      </NavRow>
      <div {...stylex.props(styles.shelf)}>
        <SegmentedControl<LabShelf>
          fullWidth
          size="sm"
          aria-label={t("title")}
          value={shelf}
          onValueChange={(next) => amend(addressURL({ ...address, shelf: next }))}
          options={(["all", ...LAB_KINDS] as const).map((value) => ({ value, label: t(value) }))}
        />
      </div>
      <ScrollShadow ref={list} hideScrollBar {...stylex.props(styles.list)}>
        <HoverTrack>
          {catalog.groups(shelf).map(({ title, stories }) => (
            <nav
              key={title.en}
              aria-label={localize(title, locale)}
              {...stylex.props(styles.group)}
            >
              <div {...stylex.props(styles.label, type.uiSm)}>{localize(title, locale)}</div>
              {stories.map((story) => {
                const href = addressURL({ ...address, storyId: story.id, variantId: null });
                const current = story.id === storyId;
                return (
                  <NavRow
                    key={story.id}
                    active={current}
                    aria-current={current ? "page" : undefined}
                    nativeButton={false}
                    render={<a role="link" href={href} />}
                    onClick={(event) => follow(event, href)}
                  >
                    {localize(story.title, locale)}
                  </NavRow>
                );
              })}
            </nav>
          ))}
        </HoverTrack>
      </ScrollShadow>
    </aside>
  );
}
