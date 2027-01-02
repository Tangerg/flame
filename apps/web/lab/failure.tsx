import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect } from "react";
import { color, face, leading, space, surface, type, weight } from "@flame/ui/tokens.stylex";
import { typeScaleVariables } from "@flame/ui/typography";
import { addressURL, readAppearance } from "./address";
import { messages } from "./messages";

const styles = stylex.create({
  page: {
    boxSizing: "border-box",
    height: "100dvh",
    padding: space.s6,
    overflow: "auto",
    overflowWrap: "anywhere",
    backgroundColor: surface.canvas,
    color: color.foreground,
  },
  title: { margin: 0, fontWeight: weight.semibold },
  detail: {
    maxWidth: "80ch",
    marginBlock: space.s4,
    whiteSpace: "pre-wrap",
    lineHeight: leading.relaxed,
  },
  restart: {
    color: color.accentSoftForeground,
    textDecorationLine: "underline",
    textUnderlineOffset: "0.2em",
  },
});

/** Stands in for a page that did not start. Its appearance may not have started either. */
export function Failure({ error }: { error: unknown }) {
  const appearance = readAppearance(new URLSearchParams(window.location.search));
  const { theme, fontSize, locale } = appearance;
  useLayoutEffect(() => {
    const { dataset, style } = document.documentElement;
    const isSystemDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
    dataset.theme = theme === "system" ? (isSystemDark ? "dark" : "light") : theme;
    for (const [name, value] of Object.entries(typeScaleVariables(fontSize))) {
      style.setProperty(name, value);
    }
  }, [theme, fontSize]);
  return (
    <main role="alert" lang={locale} {...stylex.props(styles.page)}>
      <h1 {...stylex.props(styles.title, type.displaySm)}>{messages.renderError[locale]}</h1>
      <pre {...stylex.props(styles.detail, face.mono, type.code)}>
        {error instanceof Error ? error.message : String(error)}
      </pre>
      <a
        href={addressURL({ ...appearance, shelf: "all", storyId: null, variantId: null })}
        {...stylex.props(styles.restart, type.uiMd)}
      >
        {messages.restart[locale]}
      </a>
    </main>
  );
}
