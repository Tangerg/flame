import * as stylex from "@stylexjs/stylex";
import { RecordTime } from "../basic/record-time";
import { RecordMeta, RecordSummary } from "../basic/records";
import { vocab } from "../vocabulary";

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
  return (
    <RecordSummary
      title={title}
      status={pinned && <RecordMeta>{pinned}</RecordMeta>}
      time={
        <RecordTime
          at={time}
          locale={locale}
          variant={precise ? "moment" : "relative"}
          precision="second"
        />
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
