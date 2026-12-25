import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion } from "motion/react";
import { ButtonPrimitive } from "@flame/ui";
import { color, motion as motionToken } from "@flame/ui/tokens.stylex";
import { Slot } from "@/extensions/host/Slot";
import { Trans, useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { splitFilePath } from "@/lib/path";
import { FolderPicker } from "./FolderPicker";
import { OpeningPage, openingStyles } from "./OpeningPage";
import { useStartingPlace, type StartingPlace } from "./startingPlace";

const styles = stylex.create({
  /** Clicks beside the page reach the reading area under it. */
  still: { pointerEvents: "none" },
  folder: {
    pointerEvents: "auto",
    font: "inherit",
    letterSpacing: "inherit",
    color: "inherit",
    cursor: { default: "pointer", ":disabled": "default" },
    textDecorationLine: "underline",
    textDecorationStyle: "dotted",
    textDecorationThickness: "1px",
    textUnderlineOffset: "0.25em",
    textDecorationColor: {
      default: color.foregroundFaint,
      "@media (hover: hover)": { default: null, ":hover:not(:disabled)": color.foreground },
    },
    transitionProperty: "text-decoration-color",
    transitionDuration: motionToken.fast,
  },
  setup: { pointerEvents: "auto", display: { default: null, ":empty": "none" } },
});

/** Fills the empty reading area. It stands clear of the composer, so starting work moves nothing. */
export function SessionWelcome({ shown }: { shown: boolean }) {
  const place = useStartingPlace();
  const { placementTransition, disclosureExitTransition } = useMotion();
  return (
    <AnimatePresence initial={false}>
      {shown && place && (
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1, transition: placementTransition }}
          // The area grows as the tray folds. Rising by as much holds the title still while it fades.
          exit={{ opacity: 0, y: -18, transition: disclosureExitTransition }}
          {...stylex.props(openingStyles.stage, styles.still)}
        >
          <OpeningPage title={<WelcomeTitle place={place} />}>
            <Slot name="chat.empty" className={stylex.props(styles.setup).className} />
          </OpeningPage>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

function WelcomeTitle({ place }: { place: StartingPlace }) {
  const t = useT();
  const folder = place.folder && splitFilePath(place.folder.path).name;
  if (!folder) return t("welcome.title");
  return (
    <Trans
      i18nKey="welcome.titleInFolder"
      values={{ folder }}
      components={{
        folder: place.fixed ? <span /> : <WelcomeFolder place={place} name={folder} />,
      }}
    />
  );
}

function WelcomeFolder({ place, name }: { place: StartingPlace; name: string }) {
  const t = useT();
  return (
    <FolderPicker place={place} placement="bottom">
      {(menu, props) => (
        <ButtonPrimitive
          {...props}
          aria-label={t("composer.folder.change", { folder: name })}
          aria-haspopup={menu ? undefined : "dialog"}
          {...stylex.props(styles.folder)}
        >
          {name}
        </ButtonPrimitive>
      )}
    </FolderPicker>
  );
}
