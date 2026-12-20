import type { en } from "./en";

export const de = {
  previousPage: "Vorherige Seite",
  nextPage: "Nächste Seite",
  title: "Hintergrundarbeit",
  loading: "Wird geladen…",
  settings: "Hintergrundeinstellungen",
  usage:
    "{{active}} / {{maxActive}} aktiv · heute {{daily}} / {{maxDaily}} angenommen (UTC)",
  paused: "Neue Hintergrundläufe sind pausiert.",
  pause: "Neue Hintergrundläufe pausieren",
  maxActive: "Parallele Läufe",
  maxDaily: "Tageslimit",
  cancel: "Abbrechen",
  save: "Speichern",
  project: "Projekt-ID {{id}}",
  loadFailed: "Hintergrundarbeit konnte nicht geladen werden.",
  chooseProject: "Öffnen Sie die Hintergrundarbeit aus einem Projekt.",
  refresh: "Aktualisieren",
  recover: "Ursprünglichen Speichervorgang prüfen",
  recent: "Letzte Läufe",
  saveFailed: "Die Hintergrundeinstellungen konnten nicht gespeichert werden.",
  sessionUnavailable:
    "Die ursprüngliche Unterhaltung ist nicht mehr verfügbar.",
} satisfies Record<keyof typeof en, string>;
