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
  pullRequests: "Enlaces a solicitudes de incorporación, uno por línea",
  cancel: "Cancelar",
  save: "Guardar",
  project: "ID del proyecto {{id}}",
  loadFailed: "No se pudo cargar el trabajo en segundo plano.",
  chooseProject: "Abre el trabajo en segundo plano desde un proyecto.",
  refresh: "Actualizar",
  recover: "Recuperar el guardado original",
  recent: "Ejecuciones recientes",
  saveFailed: "No se pudieron guardar los ajustes de segundo plano.",
  sessionUnavailable: "La conversación original ya no está disponible.",
} satisfies Record<keyof typeof en, string>;
