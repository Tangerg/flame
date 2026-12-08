import { createContext, use, type ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import { DangerIcon, InfoIcon, SuccessIcon, WarningIcon } from "./icons";
import {
  alertVariants,
  type AlertVariants,
} from "./styles/components/alert.styles";

type Status = NonNullable<AlertVariants["status"]>;

const AlertContext = createContext<{
  slots: ReturnType<typeof alertVariants>;
  status: Status;
}>({ slots: alertVariants(), status: "default" });

const STATUS_ICON = {
  default: InfoIcon,
  accent: InfoIcon,
  success: SuccessIcon,
  warning: WarningIcon,
  danger: DangerIcon,
} satisfies Record<Status, unknown>;

export interface AlertProps
  extends ComponentPropsWithRef<"div">, AlertVariants {}

function AlertRoot({ className, status = "default", ...props }: AlertProps) {
  const slots = alertVariants({ status });
  return (
    <AlertContext value={{ slots, status }}>
      <div
        data-slot="alert-root"
        // A problem interrupts assistive technology; any other status waits its turn.
        role={status === "danger" || status === "warning" ? "alert" : "status"}
        {...props}
        className={clsx(slots.base(), className)}
      />
    </AlertContext>
  );
}

function AlertIndicator({
  children,
  className,
  ...props
}: ComponentPropsWithRef<"div">) {
  const { slots, status } = use(AlertContext);
  const Glyph = STATUS_ICON[status];
  return (
    <div
      data-slot="alert-indicator"
      {...props}
      className={clsx(slots.indicator(), className)}
    >
      {children ?? <Glyph data-slot="alert-default-icon" />}
    </div>
  );
}

function AlertContent({ className, ...props }: ComponentPropsWithRef<"div">) {
  const { slots } = use(AlertContext);
  return (
    <div
      data-slot="alert-content"
      {...props}
      className={clsx(slots.content(), className)}
    />
  );
}

function AlertTitle({ className, ...props }: ComponentPropsWithRef<"p">) {
  const { slots } = use(AlertContext);
  return (
    <p
      data-slot="alert-title"
      {...props}
      className={clsx(slots.title(), className)}
    />
  );
}

function AlertDescription({
  className,
  ...props
}: ComponentPropsWithRef<"span">) {
  const { slots } = use(AlertContext);
  return (
    <span
      data-slot="alert-description"
      {...props}
      className={clsx(slots.description(), className)}
    />
  );
}

export const Alert = Object.assign(AlertRoot, {
  Root: AlertRoot,
  Indicator: AlertIndicator,
  Content: AlertContent,
  Title: AlertTitle,
  Description: AlertDescription,
});
