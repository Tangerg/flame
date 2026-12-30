import * as stylex from "@stylexjs/stylex";
import { Link } from "./link";
import { Metadata } from "./metadata";
import { RecordBody } from "./records";
import { space } from "../tokens.stylex";

const styles = stylex.create({
  resource: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    minWidth: 0,
    gap: space.s1,
  },
});

/** A source with an optional human name and note. */
export interface ResourceLinkProps {
  uri: string;
  title?: string;
  description?: string;
}

/** Shows the original address even when a title names the destination. */
export function ResourceLink({ uri, title, description }: ResourceLinkProps) {
  const name = title?.trim() ? title : uri;
  return (
    <div
      data-slot="resource-link"
      data-copyable=""
      {...stylex.props(styles.resource)}
    >
      <RecordBody>
        <Link.External href={uri}>{name}</Link.External>
      </RecordBody>
      {name !== uri && <Metadata dir="ltr">{uri}</Metadata>}
      {description && <Metadata>{description}</Metadata>}
    </div>
  );
}
