import * as stylex from "@stylexjs/stylex";
import { type ComponentPropsWithoutRef, type ReactNode } from "react";
import {
  ButtonPrimitive,
  DiffFileTooltip,
  Disclosure,
  FileIcon,
  ReviewCounts,
  ReviewPath,
  vocab,
  type ReviewFile,
} from "@flame/ui";
import { color, motion, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { reveal } from "@/ui/atoms/reveal";

export const fileRow = stylex.create({
  heading: { display: "flex", alignItems: "center", minWidth: 0 },
  name: { flex: 1, minWidth: 0 },
  row: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    width: "100%",
    minWidth: 0,
    minHeight: "max(var(--control-height-md), var(--control-target-min))",
    paddingInline: space.s2_5,
    borderWidth: 0,
    borderRadius: radius.row,
    color: color.foreground,
    textAlign: "start",
    backgroundColor: "transparent",
  },
  action: {
    backgroundColor: {
      default: "transparent",
      ":hover": { default: null, "@media (hover: hover)": surface.hover },
    },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
});

function FileLabel({ file }: { file: ReviewFile }) {
  return (
    <>
      <FileIcon path={file.path} size="md" {...stylex.props(vocab.muted, vocab.hold)} />
      <ReviewPath {...file} />
      <ReviewCounts {...file} />
    </>
  );
}

/** A file on a line of its own, which a press opens when it can. */
export function AgentFileRow({
  file,
  onOpen,
  children,
  ...props
}: Omit<ComponentPropsWithoutRef<"button">, "className" | "style" | "title" | "onClick"> & {
  file: ReviewFile;
  onOpen?: (origin: HTMLElement) => void;
  children?: ReactNode;
}) {
  const content = (
    <>
      <FileLabel file={file} />
      {children}
    </>
  );
  return (
    <DiffFileTooltip file={file}>
      {onOpen ? (
        <ButtonPrimitive
          {...props}
          onClick={({ currentTarget }) => onOpen(currentTarget)}
          {...stylex.props(fileRow.row, fileRow.action)}
        >
          {content}
        </ButtonPrimitive>
      ) : (
        <div
          tabIndex={file.previous ? 0 : undefined}
          data-focus-inset=""
          {...stylex.props(fileRow.row)}
        >
          {content}
        </div>
      )}
    </DiffFileTooltip>
  );
}

/** Keep actions on the current file separate from opening its recorded changes. */
export function AgentFileDisclosure({
  file,
  defaultOpen,
  action,
  children,
}: {
  file: ReviewFile;
  defaultOpen?: boolean;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Disclosure defaultOpen={defaultOpen}>
      <div {...stylex.props(fileRow.heading, reveal.host)}>
        <Disclosure.Heading className={stylex.props(fileRow.name).className}>
          <DiffFileTooltip file={file}>
            <Disclosure.Trigger
              render={<ButtonPrimitive />}
              type="button"
              data-focus-inset=""
              className={stylex.props(fileRow.row, fileRow.action, typeStep.uiMd).className}
            >
              <FileLabel file={file} />
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </DiffFileTooltip>
        </Disclosure.Heading>
        {action}
      </div>
      <Disclosure.Content>{children}</Disclosure.Content>
    </Disclosure>
  );
}
