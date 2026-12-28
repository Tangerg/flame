import { useEffect, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { AsyncContent, Checkbox, EmptyState, Notice } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function NoticeExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [state, setState] = useState(variant);
  const saved = state === views.success.id;
  const failed = state === views.retry.id;
  const warning = state === views.warning.id;
  return (
    <Notice
      status={saved ? "success" : failed ? "danger" : warning ? "warning" : "default"}
      action={{
        label: saved ? copy.undoSave : failed ? copy.retryRead : copy.save,
        onClick: () => {
          setState(saved ? views.info.id : views.success.id);
          observe(saved ? "undo" : failed ? "retry" : "save");
        },
      }}
    >
      {saved
        ? copy.saved
        : failed
          ? copy.readerFailure
          : warning
            ? copy.unsavedChanges
            : copy.saveLater}
    </Notice>
  );
}

export function AsyncContentExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const group = useRef<HTMLDivElement>(null);
  const [state, setState] = useState(variant);
  const [retrying, setRetrying] = useState(false);
  useEffect(() => {
    if (!retrying) return;
    const timer = window.setTimeout(() => {
      setState(views.ready.id);
      setRetrying(false);
    }, 600);
    return () => window.clearTimeout(timer);
  }, [retrying]);

  const files = [copy.sampleFile, copy.notesFile];
  if (state === views.ready.id) files.push(copy.budgetFile);
  const initial = state === views.loading.id || state === views.retry.id;
  return (
    <div
      ref={group}
      role="group"
      aria-label={copy.recentFiles}
      tabIndex={-1}
      {...stylex.props(styles.stack)}
    >
      <AsyncContent
        value={initial ? undefined : state === views.empty.id ? [] : files}
        loading={{ label: copy.loadingFiles, count: 3, variant: "compact" }}
        failure={
          state === views.stale.id || state === views.retry.id
            ? {
                title: copy.filesUnavailable,
                staleTitle: copy.staleFiles,
                message: copy.connectionLost,
                retry: {
                  label: copy.retryRead,
                  finalFocus: group,
                  isPending: retrying,
                  onClick: () => {
                    setRetrying(true);
                    observe("retry");
                  },
                },
              }
            : undefined
        }
      >
        {(items) =>
          items.length === 0 ? (
            <EmptyState title={copy.noFiles} size="compact" />
          ) : (
            items.map((file) => (
              <Checkbox
                key={file}
                onCheckedChange={(checked) => observe(checked ? "check" : "uncheck", file)}
              >
                {file}
              </Checkbox>
            ))
          )
        }
      </AsyncContent>
    </div>
  );
}
