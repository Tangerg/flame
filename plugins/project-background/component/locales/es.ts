import type { en } from "./en";

export const es = {
  title: "Trabajo en segundo plano",
  loading: "Cargando…",
  settings: "Ajustes de segundo plano",
  usage:
    "{{active}} / {{maxActive}} activos · {{daily}} / {{maxDaily}} aceptados hoy (UTC)",
  paused: "Las nuevas ejecuciones están en pausa.",
  pause: "Pausar nuevas ejecuciones",
  maxActive: "Ejecuciones simultáneas",
  maxDaily: "Límite diario",
  project: "ID del proyecto {{id}}",
  loadFailed: "No se pudo cargar el trabajo en segundo plano.",
  chooseProject: "Abre el trabajo en segundo plano desde un proyecto.",
  recover: "Recuperar el guardado original",
  recent: "Ejecuciones recientes",
  saveFailed: "No se pudieron guardar los ajustes de segundo plano.",
} satisfies Record<keyof typeof en, string>;
