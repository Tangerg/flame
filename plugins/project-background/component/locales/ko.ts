import type { en } from "./en";

export const ko = {
  previousPage: "이전 페이지",
  nextPage: "다음 페이지",
  title: "백그라운드 작업",
  loading: "불러오는 중…",
  settings: "백그라운드 설정",
  usage:
    "활성 {{active}} / {{maxActive}} · 오늘 수락 {{daily}} / {{maxDaily}} (UTC)",
  paused: "새 백그라운드 실행이 일시 중지되었습니다.",
  pause: "새 백그라운드 실행 일시 중지",
  maxActive: "동시 실행 수",
  maxDaily: "일일 실행 한도",
  cancel: "취소",
  save: "저장",
  project: "프로젝트 ID {{id}}",
  loadFailed: "백그라운드 작업을 불러올 수 없습니다.",
  chooseProject: "프로젝트에서 백그라운드 작업을 여세요.",
  refresh: "새로고침",
  recover: "원래 저장 결과 확인",
  recent: "최근 실행",
  saveFailed: "백그라운드 설정을 저장할 수 없습니다.",
  sessionUnavailable: "원래 대화를 더 이상 열 수 없습니다.",
} satisfies Record<keyof typeof en, string>;
