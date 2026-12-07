import * as stylex from "@stylexjs/stylex";
import { readViewSource, type InstalledViewTarget } from "@flame/component-sdk/view-reference";
import { Button, copyText } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  actions: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s1,
    marginBlockEnd: space.s2,
  },
});

function SourceActions({
  source,
  text,
  onNavigate,
}: {
  source: InstalledViewTarget;
  text: string;
  onNavigate?: (open: () => void) => void;
}) {
  const { navigation } = useWorkspace();
  const { messages } = useNotifications();
  const t = useT();
  return (
    <div {...stylex.props(styles.actions)}>
      <Button
        size="sm"
        variant="ghost"
        onClick={(event) => {
          const origin = event.currentTarget;
          const open = () =>
            navigation.openView(source.view, {
              target: source.target,
              origin: onNavigate ? undefined : origin,
            });
          if (onNavigate) onNavigate(open);
          else open();
        }}
      >
        {t("reference.openSource")}
      </Button>
      <Button
        size="sm"
        variant="ghost"
        onClick={() =>
          void copyText(text).then((copied) =>
            messages.notify(
              copied ? "info" : "error",
              t(copied ? "common.copied" : "common.copyFailed"),
            ),
          )
        }
      >
        {t("reference.copy")}
      </Button>
    </div>
  );
}

export function ViewReferenceBody({
  text,
  onNavigate,
}: {
  text: string;
  onNavigate?: (open: () => void) => void;
}) {
  const source = readViewSource(text, new URL(window.location.href));
  if (!source) return text;
  return (
    <>
      <SourceActions source={source} text={text} onNavigate={onNavigate} />
      {source.text}
    </>
  );
}
