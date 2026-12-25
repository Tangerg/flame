import {
  useSessionOpener,
  type WorkbenchContext,
  type ComponentSessionOpenOptions,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  Notice,
  RecordButton,
  RecordGroup,
  RecordSummary,
} from "@flame/ui";
import { addressText, RESEARCH_VIEW } from "./address";
import type { Claim, Material } from "./operations";

type ResearchNotice = { target: string; title: string; status?: string };

export function researchNotices(
  projectId: string,
  claims: readonly Claim[],
  materials: readonly Material[],
  t: Translate,
): ResearchNotice[] {
  return [
    ...claims
      .filter(({ state }) => state !== "current")
      .map(({ id, statement, state }) => ({
        target: addressText({ projectId, opened: { part: "claims", id } }),
        title: statement ?? t("claim.withheld"),
        status: t(`claim.${state}`),
      })),
    ...materials.flatMap(({ id, title, missingPdfPages = [] }) =>
      missingPdfPages.map((page) => ({
        target: addressText({
          projectId,
          opened: { part: "materials", id, page },
        }),
        title,
        status: t("inboxGap", { page }),
      })),
    ),
  ];
}

export function ResearchNoticeRows({
  context,
  notices,
}: {
  context: WorkbenchContext;
  notices: ResearchNotice[];
}) {
  return (
    <RecordGroup variant="list" hidden={!notices.length}>
      {notices.map(({ target, title, status }) => (
        <RecordButton
          key={target}
          disabled={!context.views}
          onClick={(event) =>
            context.views?.open(RESEARCH_VIEW, target, event.currentTarget)
          }
        >
          <RecordSummary title={title} description={status} />
        </RecordButton>
      ))}
    </RecordGroup>
  );
}

export function InboxSessionLink({
  context,
  sessionId,
  label,
  description,
  request,
  t,
}: {
  context: WorkbenchContext;
  sessionId: string;
  label: string;
  description?: string;
  request?: ComponentSessionOpenOptions["request"];
  t: Translate;
}) {
  const session = useSessionOpener(context, t);
  const open = () =>
    session.open?.(sessionId, request ? { request } : { refreshHistory: true });
  return (
    <>
      {description ? (
        <RecordButton disabled={!session.open} onClick={open}>
          <RecordSummary
            title={<bdi>{label}</bdi>}
            description={<bdi>{description}</bdi>}
          />
        </RecordButton>
      ) : (
        <Button disabled={!session.open} onClick={open} variant="ghost">
          {label}
        </Button>
      )}
      {session.failure && (
        <Notice status="warning">{session.failure.text}</Notice>
      )}
    </>
  );
}
