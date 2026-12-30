import * as stylex from "@stylexjs/stylex";
import { useInView } from "motion/react";
import { useRef } from "react";
import { color, motion, space, surface, type, weight } from "@flame/ui/tokens.stylex";
import { addressURL, type LabAddress } from "../address";
import { catalog } from "../catalog";
import { messages } from "../messages";
import { localize, type ComponentStory, type LabStory } from "../story";
import { Picture } from "./Example";
import { PageLink } from "./navigation";
import { pageStyles } from "./pageStyles";

const styles = stylex.create({
  groups: { display: "grid", gap: space.s16, marginBlockStart: space.s12 },
  grid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fill, minmax(300px, 1fr))",
    columnGap: space.s6,
    rowGap: space.s10,
    marginBlockStart: space.s5,
  },
  card: { display: "block", minWidth: 0, borderRadius: 20, outlineOffset: 4 },
  frame: {
    display: "grid",
    justifyItems: "center",
    alignContent: "safe center",
    height: 232,
    overflow: "hidden",
    paddingInline: space.s5,
    paddingBlock: space.s6,
    borderRadius: 20,
    backgroundColor: surface.canvas,
    boxShadow: {
      default: "var(--surface-shadow)",
      ":is(a:hover > *)": "var(--surface-shadow), 0 10px 24px -8px rgb(0 0 0 / 12%)",
    },
    transform: { default: null, ":is(a:hover > *)": "translateY(-2px)" },
    transitionProperty: "box-shadow, transform",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  column: { zoom: 0.745 },
  reading: { zoom: 0.62 },
  caption: {
    display: "flex",
    alignItems: "baseline",
    justifyContent: "space-between",
    gap: space.s3,
    marginBlockStart: space.s3,
    paddingInline: space.s1,
  },
  name: { fontWeight: weight.medium },
  identifier: { color: color.muted },
});

function Card({ story, address }: { story: ComponentStory; address: LabAddress }) {
  const card = useRef<HTMLAnchorElement>(null);
  const near = useInView(card, { once: true, margin: "600px 0px" });
  const { locale } = address;
  return (
    <PageLink
      ref={card}
      href={addressURL({ ...address, storyId: story.id, variantId: null })}
      {...stylex.props(styles.card)}
    >
      <div inert {...stylex.props(styles.frame)}>
        <div {...stylex.props(story.fit !== "content" && styles[story.fit])}>
          {near && <Picture story={story} variantId={story.variants[0].id} locale={locale} />}
        </div>
      </div>
      <div {...stylex.props(styles.caption)}>
        <span {...stylex.props(styles.name)}>{localize(story.title, locale)}</span>
        {locale !== "en" && (
          <span {...stylex.props(styles.identifier, type.uiSm)}>{story.title.en}</span>
        )}
      </div>
    </PageLink>
  );
}

const isComponent = (story: LabStory): story is ComponentStory => story.kind !== "scene";

export function Overview({ address }: { address: LabAddress }) {
  const { locale, shelf } = address;
  return (
    <>
      <h1 {...stylex.props(pageStyles.title)}>{localize(messages.title, locale)}</h1>
      <div {...stylex.props(styles.groups)}>
        {catalog.groups(shelf).map(({ title, stories }) => {
          const components = stories.filter(isComponent);
          return components.length ? (
            <section key={title.en}>
              <h2 {...stylex.props(pageStyles.heading)}>{localize(title, locale)}</h2>
              <div {...stylex.props(styles.grid)}>
                {components.map((story) => (
                  <Card key={story.id} story={story} address={address} />
                ))}
              </div>
            </section>
          ) : null;
        })}
      </div>
    </>
  );
}
