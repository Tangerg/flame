import * as stylex from "@stylexjs/stylex";
import { Icon, Tooltip } from "@flame/ui";
import { ArrowLeft, ArrowRight, Code } from "@flame/icons/react";
import type { ReactNode } from "react";
import { addressURL, type LabAddress } from "../address";
import { catalog } from "../catalog";
import { messages } from "../messages";
import { localize, type LabStory } from "../story";
import { follow } from "./navigation";
import { pageStyles } from "./pageStyles";

const SOURCE = "https://github.com/Tangerg/flame/blob/main/";

function LinkButton({
  href,
  label,
  outside,
  children,
}: {
  href: string;
  label: string;
  outside?: boolean;
  children: ReactNode;
}) {
  return (
    <Tooltip.Button
      isIconOnly
      variant="ghost"
      aria-label={label}
      nativeButton={false}
      render={
        outside ? (
          <a role="link" href={href} target="_blank" rel="noreferrer" />
        ) : (
          <a role="link" href={href} />
        )
      }
      onClick={outside ? undefined : (event) => follow(event, href)}
    >
      {children}
    </Tooltip.Button>
  );
}

/** The name of a story, its neighbours on the shelf and its source. */
export function PageHeader({
  story,
  address,
  children,
}: {
  story: LabStory;
  address: LabAddress;
  children?: ReactNode;
}) {
  const { locale, shelf } = address;
  const t = (key: keyof typeof messages) => localize(messages[key], locale);
  const siblings = catalog.list(shelf);
  const index = siblings.indexOf(story);
  const neighbour = (step: number) => (index < 0 ? undefined : siblings[index + step]);
  const link = (label: string, glyph: typeof ArrowLeft, to: LabStory | undefined) =>
    to && (
      <LinkButton
        label={`${label} · ${localize(to.title, locale)}`}
        href={addressURL({ ...address, storyId: to.id, variantId: null })}
      >
        <Icon glyph={glyph} />
      </LinkButton>
    );
  return (
    <header>
      <div {...stylex.props(pageStyles.header)}>
        <h1 {...stylex.props(pageStyles.title)}>
          <span>{localize(story.title, locale)}</span>
          {locale !== "en" && story.kind !== "scene" && (
            <span {...stylex.props(pageStyles.identifier)}>{story.title.en}</span>
          )}
        </h1>
        {children}
        <LinkButton outside label={t("source")} href={SOURCE + story.source}>
          <Icon glyph={Code} />
        </LinkButton>
        {link(t("previous"), ArrowLeft, neighbour(-1))}
        {link(t("next"), ArrowRight, neighbour(1))}
      </div>
      <p {...stylex.props(pageStyles.summary)}>{localize(story.summary, locale)}</p>
    </header>
  );
}
