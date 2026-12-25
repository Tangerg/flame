import * as stylex from "@stylexjs/stylex";
import { useCopy, Alert, Icon, Button } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { useComposer } from "@/features/composer/public/composer";
import { type ComposerAccess } from "@/features/composer/public/composer";
import { useT } from "@/lib/i18n/index";
import { useHeld } from "@/lib/useHeld";
import { TextButton } from "@/ui/index";

const styles = stylex.create({
  actions: { display: "flex", flexWrap: "wrap", gap: space.s3, marginTop: space.s1 },
});

// The editor's place is held from the start, and drafts are usually back within a frame or two.
const LOADING_WORTH_SAYING_MS = 1_000;

export function ComposerPersistenceNotice() {
  const composer = useComposer();
  const persistence = composer.usePersistenceState();
  const t = useT();
  const copyDrafts = useCopy(composer.getRecoveryDrafts(), t("composer.persistence.copy"));
  const loading = persistence.status === "loading";
  const loadingLong = useHeld(loading, LOADING_WORTH_SAYING_MS);

  if (loading && !loadingLong) return null;
  if (persistence.status === "saved" || (persistence.status === "pending" && !persistence.retrying))
    return null;

  const message =
    persistence.status === "loading"
      ? "composer.persistence.loading"
      : persistence.status === "pending"
        ? "composer.persistence.pending"
        : persistence.status === "recovery-required"
          ? "composer.persistence.recoveryRequired"
          : persistence.operation === "read"
            ? "composer.persistence.readFailed"
            : "composer.persistence.saveFailed";

  return (
    <Alert
      status={
        persistence.status === "loading" || persistence.status === "pending" ? "default" : "danger"
      }
    >
      <Alert.Indicator />
      <Alert.Content>
        <Alert.Description>
          {t(message)}
          <div {...stylex.props(styles.actions)}>
            {(persistence.status === "failed" ||
              (persistence.status === "pending" && persistence.retrying)) && (
              <PersistenceRetry
                composer={composer}
                pending={persistence.status === "pending"}
                label={t("common.retry")}
              />
            )}
            <TextButton tone="accent" onClick={() => void copyDrafts()}>
              {t("composer.persistence.copy")}
            </TextButton>
          </div>
        </Alert.Description>
      </Alert.Content>
    </Alert>
  );
}

function PersistenceRetry({
  composer,
  pending,
  label,
}: {
  composer: ComposerAccess;
  pending: boolean;
  label: string;
}) {
  return (
    <TextButton
      tone="accent"
      isPending={pending}
      onClick={() => {
        const restore = composer.captureFocus();
        composer.retryPersistence();
        restore();
      }}
    >
      {label}
    </TextButton>
  );
}
