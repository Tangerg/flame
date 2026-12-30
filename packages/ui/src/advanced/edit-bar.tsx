import { Undo } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { RefObject } from "react";
import { Button } from "../basic/button";
import { type Confirmation, useActionConfirmation } from "./confirm-dialog";
import { handoffFocus, useFocusExit } from "../focus";
import { Icon } from "../basic/font-scale";
import { refusedControl } from "../basic/form-attempt";
import { Metadata } from "../basic/metadata";
import { Toolbar } from "../basic/toolbar";
import { space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  status: {
    "--ghost-hang": "inherit",
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    width: "max-content",
    maxWidth: "100%",
    overflowWrap: "anywhere",
  },
});

export interface EditBarProps {
  label: string;
  editor: RefObject<HTMLElement | null>;
  target: string | number | object | undefined;
  status: string;
  undo?: { label: string; onClick?: () => void };
  discard: Confirmation;
  action: {
    label: string;
    disabled?: boolean;
    validate?: boolean;
    onClick(): void;
  };
  disabled?: boolean;
  isPending?: boolean;
}

export function EditBar({
  label,
  editor,
  target,
  status,
  undo,
  discard,
  action,
  disabled,
  isPending,
}: EditBarProps) {
  const locked = !!(disabled || isPending);
  const confirmation = useActionConfirmation(discard, target, locked, editor);
  const exit = useFocusExit((from) => handoffFocus(from, editor.current));
  return (
    <>
      {target !== undefined && (
        <Toolbar
          ref={exit}
          label={label}
          actions={
            <>
              <Button
                size="sm"
                variant="ghost"
                disabled={locked}
                aria-haspopup="dialog"
                onClick={(event) => confirmation.open(event.currentTarget)}
              >
                {discard.label}
              </Button>
              <Button
                size="sm"
                variant="primary"
                disabled={locked || action.disabled}
                isPending={isPending}
                onClick={() => {
                  const invalid =
                    action.validate && refusedControl(editor.current);
                  if (invalid) {
                    invalid.focus();
                  } else {
                    action.onClick();
                  }
                }}
              >
                {action.label}
              </Button>
            </>
          }
        >
          <div {...stylex.props(styles.status)}>
            {undo && (
              <Tooltip.Button
                size="sm"
                variant="ghost"
                isIconOnly
                aria-label={undo.label}
                disabled={locked || !undo.onClick}
                onClick={undo.onClick}
              >
                <Icon glyph={Undo} size="sm" />
              </Tooltip.Button>
            )}
            <Metadata role="status">{status}</Metadata>
          </div>
        </Toolbar>
      )}
      {confirmation.dialog}
    </>
  );
}
