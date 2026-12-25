export const fr: Record<string, string> = {
  "event.PreToolUse": "Avant l’exécution d’un outil",
  "event.PreToolUse.matched": "Avant l’exécution de « {{tool}} »",
  "event.PostToolUse": "Après l’exécution d’un outil",
  "event.PostToolUse.matched": "Après l’exécution de « {{tool}} »",
  "event.UserPromptSubmit": "À l’envoi d’un message",
  "event.SessionStart": "Au début d’une session",
  "event.PreCompact": "Avant le compactage du contexte",
  "event.Stop": "À la fin d’une exécution",
  "event.Notification": "Quand une exécution vous attend",
  inject: "Ajouté au contexte",
  required: "Bloque en cas d’échec",
  "scope.global": "Tous les dossiers",
  "scope.repository": "Ce dépôt",
  trust: "Faire confiance aux hooks de ce dépôt",
  "trust.sub":
    "Ils exécutent des commandes sur votre ordinateur, lisez-les donc d’abord. La confiance prend fin dès qu’un des fichiers change.",
  "trust.changed": "Les hooks viennent de changer. Relisez-les, puis décidez.",
  empty: "Aucun hook pour le moment",
  "empty.sub":
    "Un hook exécute votre propre commande à un moment précis ou ajoute du texte au contexte. Écrivez-les dans ~/.flame/hooks.json pour tous les dossiers, ou dans .flame/hooks.json au sein d’un dépôt, par exemple :",
  example: "Exemple de fichier de hooks",
  "read.failed": "Impossible de lire les hooks.",
};
