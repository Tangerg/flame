import { useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { AgentDockLauncher } from "@/ui/agent/index";
import { businessMessages as messages } from "./businessMessages";
import { businessStyles as styles } from "./businessStyles";
import { localize, type LabExampleProps } from "./story";

const EVERYDAY = [
  { id: "changes", title: messages.samples.changes, icon: "file-diff" },
  { id: "files", title: messages.samples.files, icon: "folder" },
] as const;
const OCCASIONAL = [
  { id: "trajectory", title: messages.samples.trajectory, icon: "activity" },
  { id: "diagnostics", title: messages.samples.diagnostics, icon: "bug" },
] as const;

export function LauncherExample({ locale, observe }: LabExampleProps) {
  const [selected, setSelected] = useState<string | null>(null);
  const panels = (samples: typeof EVERYDAY | typeof OCCASIONAL) =>
    samples.map(({ title, ...panel }) => ({ ...panel, title: localize(title, locale) }));
  return (
    <div {...stylex.props(styles.stack)}>
      <div {...stylex.props(styles.launcher)}>
        <AgentDockLauncher
          label={localize(messages.samples.launcher, locale)}
          items={panels(EVERYDAY)}
          more={{ label: localize(messages.samples.more, locale), items: panels(OCCASIONAL) }}
          onOpen={(id) => {
            setSelected(id);
            observe("launcher.open", id);
          }}
        />
      </div>
      {selected !== null && (
        <output
          aria-label={localize(messages.samples.selected, locale)}
          {...stylex.props(styles.caption)}
        >
          {selected}
        </output>
      )}
    </div>
  );
}
