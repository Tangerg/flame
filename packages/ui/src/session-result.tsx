import * as stylex from "@stylexjs/stylex";
import { formatMoment, formatRelative } from "./date-time";
import { RecordMeta, RecordSummary } from "./records";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  source: { display: "block", minWidth: 0 },
});

export function SessionResult({
  title,
  time,
  locale,
  precise,
  workspace,
  path,
  project,
  pinned,
}: {
  title: string;
  time: string;
  locale: string;
  precise?: boolean;
  workspace?: string;
  path?: string;
  project?: string;
  pinned?: string;
}) {
  const exact = formatMoment(locale, time, "second");
  return (
    <RecordSummary
      title={title}
      status={pinned && <RecordMeta>{pinned}</RecordMeta>}
      time={
        <time dateTime={time} title={precise ? undefined : exact}>
          {precise ? exact : formatRelative(locale, time)}
        </time>
      }
      description={
        (workspace || project) && (
          <span
            title={path || undefined}
            {...stylex.props(styles.source, vocab.truncate)}
          >
            {project && <bdi>{project}</bdi>}
            {project && workspace && " · "}
            {workspace && <bdi>{workspace}</bdi>}
          </span>
        )
      }
    />
  );
}
