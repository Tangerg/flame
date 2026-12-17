import * as stylex from "@stylexjs/stylex";
import { useRef, useState, type RefObject } from "react";
import { vocab, Modal } from "@flame/ui";
import { AgentRow } from "@/ui/agent/index";
import { Icon } from "@/ui/index";
import { useT } from "@/lib/i18n/index";
import { useSetSessionProject } from "@/features/agent/public/session";
import { useProjects } from "@/features/projects/application/projectQueries";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  list: { display: "grid", gap: space.s0_5 },
  folder: { margin: 0, overflowWrap: "anywhere", userSelect: "text" },
});

// The choice settles against the Session revision the row showed; Runtime
// refuses it while a Run could observe the change.
export function MoveToProjectDialog({
  session,
  finalFocus,
  onClose,
}: {
  session: { id: string; revision: number; projectId?: string; workspacePath: string };
  finalFocus?: RefObject<HTMLElement | null>;
  onClose: () => void;
}) {
  const t = useT();
  const projects = useProjects();
  const setProject = useSetSessionProject();
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(true);
  const current = useRef<HTMLButtonElement>(null);
  const choose = async (projectId: string | null) => {
    if (busy) return;
    if (projectId === (session.projectId ?? null)) {
      setOpen(false);
      return;
    }
    setBusy(true);
    if (await setProject(session.id, session.revision, projectId)) setOpen(false);
    else setBusy(false);
  };
  const choices = (projects.data ?? []).filter(
    (project) => !project.archived || project.id === session.projectId,
  );
  return (
    <Modal
      open={open}
      onOpenChange={setOpen}
      onOpenChangeComplete={(visible) => {
        if (!visible) onClose();
      }}
    >
      <Modal.Backdrop isDismissable={!busy} isKeyboardDismissDisabled={!!busy}>
        <Modal.Container size="sm" initialFocus={current} finalFocus={finalFocus}>
          <Modal.Dialog>
            <Modal.Header>
              <Modal.Heading>{t("projects.move.title")}</Modal.Heading>
            </Modal.Header>
            <Modal.Body>
              <Modal.Description>{t("projects.move.description")}</Modal.Description>
              <p dir="ltr" {...stylex.props(styles.folder, typeStep.uiSm)}>
                {session.workspacePath}
              </p>
              <div {...stylex.props(styles.list)}>
                {choices.map((project) => (
                  <AgentRow
                    key={project.id}
                    ref={project.id === session.projectId ? current : undefined}
                    aria-current={project.id === session.projectId || undefined}
                    icon="blocks"
                    disabled={busy}
                    onClick={() => void choose(project.id)}
                    trailing={
                      project.id === session.projectId ? (
                        <Icon
                          name="check"
                          size="xs"
                          className={stylex.props(vocab.accent).className}
                        />
                      ) : undefined
                    }
                  >
                    {project.name}
                  </AgentRow>
                ))}
                <AgentRow
                  ref={session.projectId ? undefined : current}
                  aria-current={!session.projectId || undefined}
                  icon="x"
                  disabled={busy}
                  onClick={() => void choose(null)}
                  trailing={
                    !session.projectId ? (
                      <Icon
                        name="check"
                        size="xs"
                        className={stylex.props(vocab.accent).className}
                      />
                    ) : undefined
                  }
                >
                  {t("projects.move.none")}
                </AgentRow>
              </div>
            </Modal.Body>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
