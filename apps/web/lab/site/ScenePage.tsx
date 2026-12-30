import * as stylex from "@stylexjs/stylex";
import { Icon, ItemStepper, Tooltip } from "@flame/ui";
import { Maximize } from "@flame/icons/react";
import { space, surface } from "@flame/ui/tokens.stylex";
import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import { z } from "zod";
import { useScheme } from "@/lib/appearance";
import { addressURL, SCENE_REQUEST, sceneURL, type LabAddress } from "../address";
import { messages } from "../messages";
import { localize, type SceneStory } from "../story";
import { amend } from "./navigation";
import { PageHeader } from "./PageHeader";

const WINDOW = { width: 1440, height: 900 };

const request = z.strictObject({
  type: z.literal(SCENE_REQUEST),
  fixture: z.string(),
  state: z.string(),
});

const styles = stylex.create({
  tools: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    marginBlockStart: space.s8,
    marginBlockEnd: space.s4,
  },
  stepper: { width: 320 },
  stage: {
    overflow: "hidden",
    borderRadius: 20,
    backgroundColor: surface.canvas,
    boxShadow: "var(--surface-shadow)",
  },
  scene: { display: "block", borderWidth: 0, transformOrigin: "0 0" },
});

export function ScenePage({ story, address }: { story: SceneStory; address: LabAddress }) {
  const { locale } = address;
  const t = (key: keyof typeof messages) => localize(messages[key], locale);
  const scheme = useScheme();
  const stage = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLIFrameElement>(null);
  const [scale, setScale] = useState(0);
  const variant = story.variants.find(({ id }) => id === address.variantId) ?? story.variants[0];
  const src = sceneURL(variant, address, scheme);
  const choose = (variantId: string) => amend(addressURL({ ...address, variantId }));

  useLayoutEffect(() => {
    const node = stage.current;
    if (!node) return;
    const observer = new ResizeObserver(() => setScale(node.clientWidth / WINDOW.width));
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  // The recorded product lists its own scenes, and asks for the one that is pressed.
  const answer = useEffectEvent((event: MessageEvent<unknown>) => {
    if (event.origin !== window.location.origin) return;
    if (event.source !== frame.current?.contentWindow) return;
    const asked = request.safeParse(event.data);
    if (asked.success && story.variants.some(({ id }) => id === asked.data.state)) {
      choose(asked.data.state);
    }
  });
  useEffect(() => {
    const receive = (event: MessageEvent<unknown>) => answer(event);
    window.addEventListener("message", receive);
    return () => window.removeEventListener("message", receive);
  }, []);

  return (
    <article>
      <PageHeader story={story} address={address} />
      <div {...stylex.props(styles.tools)}>
        {story.variants.length > 1 ? (
          <div {...stylex.props(styles.stepper)}>
            <ItemStepper
              value={variant.id}
              onValueChange={choose}
              items={story.variants.map(({ id, title }) => ({
                value: id,
                label: localize(title, locale),
                keywords: [id],
              }))}
              labels={{
                current: localize(story.title, locale),
                previous: t("previous"),
                next: t("next"),
              }}
              search={{ label: t("findScene"), empty: t("noResults") }}
            />
          </div>
        ) : (
          <span />
        )}
        <Tooltip.Button
          isIconOnly
          variant="ghost"
          aria-label={t("openScene")}
          nativeButton={false}
          render={<a role="link" href={src} target="_blank" rel="noreferrer" />}
        >
          <Icon glyph={Maximize} />
        </Tooltip.Button>
      </div>
      <div ref={stage} {...stylex.props(styles.stage)} style={{ height: WINDOW.height * scale }}>
        <iframe
          key={src}
          ref={frame}
          src={src}
          title={localize(variant.title, locale)}
          {...WINDOW}
          {...stylex.props(styles.scene)}
          style={{ transform: `scale(${scale})` }}
        />
      </div>
    </article>
  );
}
