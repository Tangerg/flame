import * as stylex from "@stylexjs/stylex";
import { useEffect, useLayoutEffect, useState } from "react";
import { color, motion, space, type } from "@flame/ui/tokens.stylex";
import type { LabAddress } from "../address";
import { messages } from "../messages";
import { localize, type ComponentStory, type LabVariant } from "../story";
import { Specimen } from "./Example";
import { PageHeader } from "./PageHeader";
import { pageStyles } from "./pageStyles";

// A section counts as read once its heading is this far from the top.
const READING_LINE_PX = 160;

const styles = stylex.create({
  columns: {
    display: "grid",
    gridTemplateColumns: {
      default: "minmax(0, 1fr) 180px",
      "@media (width < 1240px)": "minmax(0, 1fr)",
    },
    columnGap: space.s14,
    alignItems: "start",
  },
  alone: { gridTemplateColumns: "minmax(0, 1fr)", maxWidth: 828 },
  sections: { display: "grid", gap: space.s12, marginBlockStart: space.s10 },
  section: { minWidth: 0, scrollMarginBlockStart: space.s14 },
  heading: { marginBlockEnd: space.s4 },
  outline: {
    position: "sticky",
    insetBlockStart: space.s16,
    display: { default: "grid", "@media (width < 1240px)": "none" },
    paddingBlockStart: space.s2,
  },
  outlineTitle: { marginBlockEnd: space.s2, color: color.muted },
  mark: {
    paddingBlock: space.s1,
    color: { default: color.muted, ":hover": color.foreground },
    transitionProperty: "color",
    transitionDuration: motion.color,
  },
  reading: { color: color.foreground },
});

function useSectionInView(variants: readonly LabVariant[]) {
  const [current, setCurrent] = useState(variants[0]?.id);
  useEffect(() => {
    function read() {
      const page = document.documentElement;
      const atEnd =
        page.scrollTop > 0 && page.scrollTop + page.clientHeight >= page.scrollHeight - 2;
      const passed = variants.filter(
        ({ id }) =>
          (document.getElementById(id)?.getBoundingClientRect().top ?? Infinity) < READING_LINE_PX,
      );
      setCurrent((atEnd ? variants.at(-1) : (passed.at(-1) ?? variants[0]))?.id);
    }
    read();
    window.addEventListener("scroll", read, { passive: true });
    return () => window.removeEventListener("scroll", read);
  }, [variants]);
  return current;
}

export function ComponentPage({ story, address }: { story: ComponentStory; address: LabAddress }) {
  const { locale, variantId } = address;
  const current = useSectionInView(story.variants);
  const alone = story.variants.length === 1;

  useLayoutEffect(() => {
    if (variantId) document.getElementById(variantId)?.scrollIntoView();
    // Links within the page scroll by themselves; only an arrival from elsewhere needs this.
  }, [story.id]);

  return (
    <div {...stylex.props(styles.columns, alone && styles.alone)}>
      <article>
        <PageHeader story={story} address={address} />
        <div {...stylex.props(styles.sections)}>
          {story.variants.map(({ id, title }) => (
            <section key={id} id={id} {...stylex.props(styles.section)}>
              {!alone && (
                <h2 {...stylex.props(pageStyles.heading, styles.heading)}>
                  <a href={`#${id}`}>{localize(title, locale)}</a>
                </h2>
              )}
              <Specimen story={story} variantId={id} locale={locale} />
            </section>
          ))}
        </div>
      </article>
      {!alone && (
        <nav
          aria-label={localize(messages.onThisPage, locale)}
          {...stylex.props(styles.outline, type.uiSm)}
        >
          <span {...stylex.props(styles.outlineTitle)}>
            {localize(messages.onThisPage, locale)}
          </span>
          {story.variants.map(({ id, title }) => (
            <a
              key={id}
              href={`#${id}`}
              aria-current={id === current ? "location" : undefined}
              {...stylex.props(styles.mark, id === current && styles.reading)}
            >
              {localize(title, locale)}
            </a>
          ))}
        </nav>
      )}
    </div>
  );
}
