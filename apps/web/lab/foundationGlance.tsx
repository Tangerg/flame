import { FileText, Pin } from "@flame/icons/react";
import {
  Button,
  ContentDialog,
  DialogPresence,
  Glance,
  GlanceRow,
  GlanceSection,
  Icon,
  RecordBody,
  useFocusReturn,
} from "@flame/ui";
import { useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function GlanceExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [pin, setPin] = useState<string>();
  const [reading, setReading] = useState<string>();
  const { openedFrom, finalFocus } = useFocusReturn();
  const labels = [
    copy.bankFerry,
    copy.bankPier,
    copy.bankBirds,
    copy.glanceGangway,
    copy.glanceRails,
    copy.glanceBuoy,
    copy.glanceSandbar,
    copy.glanceLight,
  ];
  const notes = copy.readerJournal.split("\n\n").map((entry, i) => {
    const [time, text] = entry.split("\n");
    return { time, text, name: labels[i]! };
  });
  const active = notes.find(({ time }) => time === reading);
  const rows = (items: readonly (typeof notes)[number][]) =>
    items.map(({ time, name }, index) => (
      <GlanceRow
        key={time}
        icon={time === pin ? Pin : FileText}
        label={name}
        title={name}
        meta={time}
        disabled={variant === views.states.id && index === 1}
        isPending={variant === views.states.id && index === 3}
        actions={
          variant === views.row.id && (
            <Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={copy.glancePin.replace("{name}", name)}
              aria-pressed={time === pin}
              onClick={() => {
                const next = pin === time ? undefined : time;
                setPin(next);
                observe("pin", next ?? null);
              }}
            >
              <Icon glyph={Pin} />
            </Button>
          )
        }
        onPress={(origin) => {
          openedFrom(origin);
          setReading(time);
          observe("openNote", time);
        }}
      />
    ));
  const morning = notes.slice(0, 4);
  return (
    <>
      <Glance
        label={copy.readerTitle}
        trigger={<Button variant="tertiary">{copy.readerTitle}</Button>}
        onOpenChange={(open) => observe("openChange", open)}
      >
        {variant === views.collapsed.id ? (
          <GlanceSection
            items={notes}
            initial={3}
            moreLabel={(count) => copy.editMore.replace("{count}", String(count))}
          >
            {rows}
          </GlanceSection>
        ) : variant === views.summary.id ? (
          <>
            <GlanceSection title={copy.glanceMorning}>{rows(morning)}</GlanceSection>
            <GlanceSection title={copy.glanceAfternoon}>{rows(notes.slice(4))}</GlanceSection>
          </>
        ) : (
          <GlanceSection>
            {rows(
              pin
                ? morning.sort((a, b) => Number(b.time === pin) - Number(a.time === pin))
                : morning,
            )}
          </GlanceSection>
        )}
      </Glance>
      <DialogPresence>
        {active && (
          <ContentDialog
            open
            title={active.name}
            closeLabel={copy.close}
            finalFocus={finalFocus}
            onClose={() => setReading(undefined)}
          >
            <RecordBody>{active.text}</RecordBody>
          </ContentDialog>
        )}
      </DialogPresence>
    </>
  );
}
