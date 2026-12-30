import { Notice, useCopy } from "@flame/ui";
import { useComposer } from "@/features/composer/public/composer";
import { useT } from "@/lib/i18n/index";
import { useHeld } from "@/lib/useHeld";
import { TextButton } from "@/ui/index";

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
  if (
    persistence.status === "saved" ||
    (persistence.status === "pending" && !persistence.retrying)
  ) {
    return null;
  }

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

  const waiting = persistence.status === "loading" || persistence.status === "pending";
  const copy = {
    label: t("composer.persistence.copy"),
    onClick: () => void copyDrafts(),
  };
  const retry = (persistence.status === "failed" || persistence.status === "pending") && {
    label: t("common.retry"),
    isPending: waiting,
    onClick: () => {
      const restore = composer.captureFocus();
      composer.retryPersistence();
      restore();
    },
  };

  return (
    <Notice status={waiting ? "default" : "danger"} action={retry || copy}>
      {t(message)}
      {retry && (
        <>
          {" "}
          <TextButton tone="accent" shape="link" onClick={copy.onClick}>
            {copy.label}
          </TextButton>
        </>
      )}
    </Notice>
  );
}
