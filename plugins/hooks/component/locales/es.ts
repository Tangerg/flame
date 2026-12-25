export const es: Record<string, string> = {
  "event.PreToolUse": "Antes de ejecutar una herramienta",
  "event.PreToolUse.matched": "Antes de ejecutar «{{tool}}»",
  "event.PostToolUse": "Después de ejecutar una herramienta",
  "event.PostToolUse.matched": "Después de ejecutar «{{tool}}»",
  "event.UserPromptSubmit": "Al enviar un mensaje",
  "event.SessionStart": "Al empezar una sesión",
  "event.PreCompact": "Antes de compactar el contexto",
  "event.Stop": "Al terminar una ejecución",
  "event.Notification": "Cuando una ejecución te espera",
  inject: "Se añade al contexto",
  required: "Bloquea si falla",
  "scope.global": "Todas las carpetas",
  "scope.repository": "Este repositorio",
  trust: "Confiar en los hooks de este repositorio",
  "trust.sub":
    "Ejecutan comandos en tu equipo, así que léelos antes. La confianza termina en cuanto cambia uno de los archivos.",
  "trust.changed": "Los hooks acaban de cambiar. Vuelve a leerlos y decide.",
  empty: "Aún no hay hooks",
  "empty.sub":
    "Un hook ejecuta tu propio comando en un momento fijo o añade texto al contexto. Escríbelos en ~/.flame/hooks.json para todas las carpetas o en .flame/hooks.json dentro de un repositorio, por ejemplo:",
  example: "Ejemplo de archivo de hooks",
  "read.failed": "No se pudieron leer los hooks.",
};
