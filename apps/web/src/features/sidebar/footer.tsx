import { iconGlyph } from "@/ui/icons/index";
import { useTheme } from "@/features/theme/public/theme";
import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion } from "motion/react";
import { useMotion } from "@/lib/motion";
import { AgentWorkIndexFooter } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { NavRow, Tooltip } from "@flame/ui";
import { useCommandShortcutLabel } from "@/features/command/public/shortcutOverrides";
import { useT } from "@/lib/i18n/index";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { isLightTheme, toggleThemeScheme } from "@/features/theme/public/scheme";
import { Slot } from "@/extensions/host/Slot";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { useAppearance } from "@/features/theme/public/appearance";
import { space } from "@flame/ui/tokens.stylex";
const sf = stylex.create({
  centre: { display: "grid", placeItems: "center" },
  statusLine: { display: "flex", alignItems: "center", gap: space.s0_5 },
  settings: { flexGrow: 1, flexShrink: 1, flexBasis: 0, minWidth: 0 },
});

function ThemeToggle() {
  const { glyphSwapTransition } = useMotion();
  const t = useT();
  const themeAccess = useTheme();
  const theme = useAppearance((s) => s.theme);
  const shortcut = useCommandShortcutLabel("settings.toggle-theme");
  const isLight = isLightTheme(themeAccess, theme);
  return (
    <Tooltip.Button
      onClick={() => toggleThemeScheme(themeAccess)}
      data-chrome-focus=""
      aria-label={t(isLight ? "theme.switchToDark" : "theme.switchToLight")}
      shortcut={shortcut}
      placement="top end"
      variant="ghost"
      size="sm"
      isIconOnly
    >
      <AnimatePresence initial={false} mode="popLayout">
        <motion.span
          key={isLight ? "moon" : "sun"}
          className={stylex.props(sf.centre).className}
          initial={{ opacity: 0, scale: 0.25, filter: "blur(4px)" }}
          animate={{ opacity: 1, scale: 1, filter: "blur(0px)" }}
          exit={{ opacity: 0, scale: 0.25, filter: "blur(4px)" }}
          transition={glyphSwapTransition}
        >
          <Icon name={isLight ? "moon" : "sun"} />
        </motion.span>
      </AnimatePresence>
    </Tooltip.Button>
  );
}

function SidebarFooter() {
  const t = useT();
  const actions = useWorkIndexActions();

  return (
    <AgentWorkIndexFooter>
      <NavRow
        icon={iconGlyph("settings")}
        className={stylex.props(sf.settings).className}
        onClick={(event) => actions.openSettings(event.currentTarget)}
      >
        {t("sidebar.action.settings")}
      </NavRow>
      <Tooltip.Provider>
        <Slot name="sidebar.footer.status" className={stylex.props(sf.statusLine).className} />
        <ThemeToggle />
      </Tooltip.Provider>
    </AgentWorkIndexFooter>
  );
}

export const sidebarFooter = definePlugin({
  name: "flame.builtin.sidebar-footer",
  setup(ctx) {
    contributeLayout(ctx.contributions, "sidebar.footer", {
      id: "user-card",
      order: 0,
      component: SidebarFooter,
    });
  },
});
