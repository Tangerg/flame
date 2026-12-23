import * as stylex from "@stylexjs/stylex";
import { companion } from "@flame/brand-assets";
import { AnimatePresence, motion } from "motion/react";
import { ButtonPrimitive } from "@flame/ui";
import {
  color,
  motion as motionToken,
  space,
  type as typeStep,
  weight,
} from "@flame/ui/tokens.stylex";
import { Slot } from "@/extensions/host/Slot";
import { Trans, useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { splitFilePath } from "@/lib/path";
import { readingColumn as rc } from "@/features/chat/public/message/rendering";
import { FolderPicker } from "./FolderPicker";
import { useStartingPlace, type StartingPlace } from "./startingPlace";

const short = "@container (max-height: 16rem)";

const styles = stylex.create({
  stage: {
    position: "absolute",
    inset: 0,
    display: "flex",
    flexDirection: "column",
    alignItems: "center",
    justifyContent: "safe center",
    overflow: "hidden",
    pointerEvents: "none",
  },
  content: {
    display: "flex",
    flexDirection: "column",
    alignItems: "center",
    gap: space.s4,
  },
  companion: {
    display: { default: "block", [short]: "none" },
    flexShrink: 0,
    width: space.s16,
    height: space.s16,
    objectFit: "contain",
  },
  heading: {
    maxWidth: "100%",
    margin: 0,
    textWrap: "balance",
    textAlign: "center",
    overflowWrap: "anywhere",
    color: color.foreground,
    fontWeight: weight.medium,
  },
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
          {...stylex.props(styles.stage)}
        >
          <div {...stylex.props(rc.box, rc.gutter, styles.content)}>
            <img
              src={companion}
              alt=""
              width={1024}
              height={1024}
              draggable={false}
              {...stylex.props(styles.companion)}
            />
            <WelcomeHeading place={place} />
            <Slot name="chat.empty" className={stylex.props(styles.setup).className} />
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

function WelcomeHeading({ place }: { place: StartingPlace }) {
  const t = useT();
  const folder = place.folder && splitFilePath(place.folder.path).name;
  return (
    <h2 {...stylex.props(styles.heading, typeStep.displayLg)}>
      {folder ? (
        <Trans
          i18nKey="welcome.titleInFolder"
          values={{ folder }}
          components={{
            folder: place.fixed ? <span /> : <WelcomeFolder place={place} name={folder} />,
          }}
        />
      ) : (
        t("welcome.title")
      )}
    </h2>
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
