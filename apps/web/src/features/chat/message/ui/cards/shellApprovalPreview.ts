import { type Translate } from "@/lib/i18n/index";

function isPositiveInteger(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value > 0;
}

export function shellApprovalPreview(t: Translate, args: Record<string, unknown>) {
  const purpose = typeof args.description === "string" ? args.description.trim() : "";
  const timing: string[] = [];
  const remaining = { ...args };
  delete remaining.command;
  if (purpose) delete remaining.description;

  const timeout = args.timeout_millis;
  if (isPositiveInteger(timeout)) {
    const duration =
      timeout >= 1000
        ? t("duration.seconds", { sec: timeout / 1000 })
        : t("duration.milliseconds", { ms: timeout });
    timing.push(t("approval.shell.timeout", { duration }));
    delete remaining.timeout_millis;
  }

  const backgroundDelay = args.auto_background_after_seconds;
  if (args.run_in_background === true) {
    timing.push(t("approval.shell.background"));
    delete remaining.run_in_background;
  } else if (isPositiveInteger(backgroundDelay)) {
    timing.push(
      t("approval.shell.autoBackground", {
        duration: t("duration.seconds", { sec: backgroundDelay }),
      }),
    );
    delete remaining.auto_background_after_seconds;
  }

  return { purpose, timing, remaining };
}
