import { useEffect, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  AsyncContent,
  Button,
  Checkbox,
  EmptyState,
  Form,
  FormActions,
  FormField,
  Input,
  Notice,
  SkeletonForm,
  SkeletonList,
  SkeletonText,
  Switch,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function SkeletonFormExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const dialog = variant === views.dialog.id;
  const [ready, setReady] = useState(false);
  const [name, setName] = useState<string>(copy.title);
  return (
    <div {...stylex.props(styles.stack)}>
      <Switch
        checked={ready}
        onCheckedChange={(next) => {
          setReady(next);
          observe("ready", next);
        }}
      >
        {copy.showForm}
      </Switch>
      {!ready ? (
        <SkeletonForm label={copy.formLoading} variant={dialog ? "dialog" : "field"} />
      ) : dialog ? (
        <Form
          onSubmit={(event) => {
            event.preventDefault();
            const value = String(new FormData(event.currentTarget).get("name"));
            setName(value);
            observe("save", value);
          }}
        >
          <FormField>
            <Input aria-label={copy.name} name="name" defaultValue={name} />
          </FormField>
          <FormActions label={copy.formActions}>
            <Button variant="tertiary" type="reset">
              {copy.cancel}
            </Button>
            <Button variant="primary" type="submit">
              {copy.save}
            </Button>
          </FormActions>
        </Form>
      ) : (
        <FormField label={copy.name}>
          <Input value={name} onChange={(event) => setName(event.target.value)} />
        </FormField>
      )}
    </div>
  );
}

export function SkeletonListExample({ locale, variant }: LabExampleProps) {
  const layout =
    variant === views.singleLine.id
      ? "label"
      : variant === views.compact.id
        ? "compact"
        : "stacked";
  return <SkeletonList variant={layout} label={foundationMessages[locale].loadingFiles} />;
}

export function SkeletonTextExample({ locale }: LabExampleProps) {
  return <SkeletonText label={foundationMessages[locale].findWaiting} />;
}

export function NoticeExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [state, setState] = useState(variant);
  const [isClosed, setClosed] = useState(false);
  const saved = state === views.success.id;
  const failed = state === views.retry.id;
  const warning = state === views.warning.id;
  if (isClosed) return null;
  return (
    <Notice
      status={saved ? "success" : failed ? "danger" : warning ? "warning" : "default"}
      dismiss={
        warning
          ? {
              label: copy.close,
              onClick: () => {
                setClosed(true);
                observe("close");
              },
            }
          : undefined
      }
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

  const passage = variant === "text-loading" || variant === "text-retry";
  const files = [copy.sampleFile, copy.notesFile];
  if (state === views.ready.id) files.push(copy.budgetFile);
  const initial =
    state === views.loading.id || state === views.retry.id || (passage && state !== views.ready.id);
  return (
    <div
      ref={group}
      role="group"
      aria-label={passage ? copy.readerTitle : copy.recentFiles}
      tabIndex={-1}
      {...stylex.props(styles.stack)}
    >
      <AsyncContent
        value={
          initial ? undefined : passage ? copy.readerBody : state === views.empty.id ? [] : files
        }
        loading={
          passage ? (
            <SkeletonText label={copy.loadingNotes} />
          ) : (
            <SkeletonList label={copy.loadingFiles} count={3} variant="compact" />
          )
        }
        failure={
          state === views.stale.id || state === views.retry.id || state === "text-retry"
            ? {
                status: passage ? "warning" : "danger",
                title: passage ? copy.readerTitle : copy.filesUnavailable,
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
          typeof items === "string" ? (
            <span data-copyable="">{items}</span>
          ) : items.length === 0 ? (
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
