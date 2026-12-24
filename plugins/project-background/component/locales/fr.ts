import type { en } from "./en";

export const fr = {
  title: "Travail en arrière-plan",
  loading: "Chargement…",
  settings: "Paramètres de travail en arrière-plan",
  usage:
    "{{active}} / {{maxActive}} actifs · {{daily}} / {{maxDaily}} acceptés aujourd’hui (UTC)",
  paused: "Les nouvelles exécutions sont suspendues.",
  pause: "Suspendre les nouvelles exécutions",
  maxActive: "Exécutions simultanées",
  maxDaily: "Limite quotidienne",
  project: "Identifiant du projet {{id}}",
  loadFailed: "Impossible de charger le travail en arrière-plan.",
  chooseProject: "Ouvrez le travail en arrière-plan depuis un projet.",
  recover: "Récupérer l’enregistrement d’origine",
  recent: "Exécutions récentes",
  saveFailed:
    "Impossible d’enregistrer les paramètres de travail en arrière-plan.",
} satisfies Record<keyof typeof en, string>;
