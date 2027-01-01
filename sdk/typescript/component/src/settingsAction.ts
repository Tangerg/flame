import type { NoticeCommand } from "@flame/ui";
import type { Translate } from "./translate";

/** What a notice offers when its cause is settled on a page of the settings. */
export function settingsAction(
  {
    views,
  }: {
    readonly views?: {
      openSettings(page: string, origin?: HTMLElement): void;
    };
  },
  page: string,
  t: Translate,
): NoticeCommand | undefined {
  return (
    views && {
      label: t("common.openSettings"),
      onClick: ({ currentTarget }) => views.openSettings(page, currentTarget),
    }
  );
}
