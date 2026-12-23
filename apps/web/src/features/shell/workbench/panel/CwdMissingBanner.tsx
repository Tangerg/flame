import { Alert, Button } from "@flame/ui";
import { useActiveSessionProblem } from "@/features/agent/public/run";
import { useActiveSession } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useWorkIndexActions } from "@/features/navigation/public/workIndex";
import { useT } from "@/lib/i18n/index";
import { splitFilePath } from "@/lib/path";

type SessionProblem = ReturnType<typeof useActiveSessionProblem>;

/** The Runtime can find the folder gone before the client reads it again. */
export function refusedWithoutFolder(problem: SessionProblem): boolean {
  return problem?.error.code === "workspace_unavailable";
}

/** A Session keeps its folder for good, so without it the work goes on in another Session. */
export function CwdMissingBanner() {
  const t = useT();
  const session = useActiveSession();
  const problem = useActiveSessionProblem();
  const composer = useComposer();
  const { startSessionLike } = useWorkIndexActions();

  if (!session) return null;
  const { path, availability } = session.workspace;
  const refused = refusedWithoutFolder(problem);
  if (availability !== "unavailable" && !refused) return null;
  return (
    <Alert status="warning">
      <Alert.Indicator />
      <Alert.Content>
        <Alert.Title title={path}>
          {t("cwdMissing.title", { folder: splitFilePath(path).name || path })}
        </Alert.Title>
        <Alert.Description>{t("cwdMissing.body")}</Alert.Description>
      </Alert.Content>
      <Button
        size="sm"
        variant="tertiary"
        onClick={() => {
          if (refused) problem?.dismiss();
          composer.moveDraft(session.id, "");
          startSessionLike(session);
        }}
      >
        {t("cwdMissing.action.continue")}
      </Button>
    </Alert>
  );
}
