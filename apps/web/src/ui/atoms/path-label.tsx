import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";
import { color, space, type } from "@flame/ui/tokens.stylex";
import { splitFilePath } from "@/lib/path";

const styles = stylex.create({
  line: { display: "flex", alignItems: "baseline", minInlineSize: 0, gap: space.s1_5 },
  qualifiedName: { flexShrink: 0, maxInlineSize: "60%" },
  directory: { display: "flex", minInlineSize: 0, color: color.muted },
  distinguishingDirectory: { flexShrink: 0, maxInlineSize: "100%", textAlign: "left" },
});

export function PathLabel({ suffix }: { suffix: string }) {
  const { name, directory } = splitFilePath(suffix);
  // The first directory is what made this suffix distinct. Give it room before
  // the shared path, keeping the end of a long directory name visible.
  const slash = directory.indexOf("/", 1);
  const distinguishingDirectory = slash < 0 ? directory : directory.slice(0, slash);
  const remainder = slash < 0 ? "" : directory.slice(slash);

  return (
    <span {...stylex.props(styles.line)}>
      <bdi
        dir="auto"
        {...stylex.props(vocab.truncate, directory ? styles.qualifiedName : undefined)}
      >
        {name}
      </bdi>
      {directory && (
        <>
          {" "}
          <span dir="ltr" {...stylex.props(styles.directory, type.uiXs)}>
            <span dir="rtl" {...stylex.props(styles.distinguishingDirectory, vocab.truncate)}>
              <bdi dir="ltr">{distinguishingDirectory}</bdi>
            </span>
            {remainder && <span {...stylex.props(vocab.truncate)}>{remainder}</span>}
          </span>
        </>
      )}
    </span>
  );
}
