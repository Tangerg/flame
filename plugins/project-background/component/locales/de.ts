import type { en } from "./en";

export const de = {
  title: "Hintergrundarbeit",
  loading: "Wird geladen…",
  settings: "Hintergrundeinstellungen",
  usage:
    "{{active}} / {{maxActive}} aktiv · heute {{daily}} / {{maxDaily}} angenommen (UTC)",
  paused: "Neue Hintergrundläufe sind pausiert.",
  pause: "Neue Hintergrundläufe pausieren",
  maxActive: "Parallele Läufe",
  maxDaily: "Tageslimit",
  project: "Projekt-ID {{id}}",
  loadFailed: "Hintergrundarbeit konnte nicht geladen werden.",
  chooseProject: "Öffnen Sie die Hintergrundarbeit aus einem Projekt.",
  recover: "Ursprünglichen Speichervorgang prüfen",
  recent: "Letzte Läufe",
  saveFailed: "Die Hintergrundeinstellungen konnten nicht gespeichert werden.",
} satisfies Record<keyof typeof en, string>;
