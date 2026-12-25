export const fr = {
  title: "Suivi des fichiers",
  "read.failed": "Impossible de lire le suivi des fichiers",
  "empty.title": "Aucun fichier n’est suivi",
  "empty.sub":
    "Dès qu’un fichier indiqué change, vos instructions s’exécutent dans cette session.",
  "empty.noSession":
    "Ouvrez d’abord une session dotée d’un espace de travail, puis configurez-le ici.",
  follow: "Suivre des fichiers",
  stop: "Arrêter",
  "state.applying": "Application…",
  "state.watching": "Suivi en cours",
  inactive:
    "Le processus en arrière-plan ne fonctionne pas et les modifications passent inaperçues. Vérifiez le plugin dans les réglages.",
  failed: "Le suivi s’est interrompu",
  rearm: "Reprendre le suivi",
  waiting: "Des modifications attendent et seront retentées automatiquement",
  paths: "Chemins",
  instructions: "Instructions",
  session: "Session",
  folder: "Dossier",
  rule: "Règle",
  "session.current": "Cette session",
  "session.deleted": "Session supprimée",
  "session.new": "Une nouvelle session à chaque modification",
  "editor.title": "Modifier {{title}}",
  "editor.name": "Nom",
  "editor.paths.hint":
    "Un par ligne, relatif à {{folder}}. Pour un dossier, seul son contenu direct est suivi.",
  "editor.paths.outside": "{{path}} est en dehors de {{folder}}.",
  "editor.paths.many":
    "Il y a {{entered}} chemins. Une règle en accepte {{limit}} au maximum.",
  "editor.instructions.hint":
    "Elles s’exécutent dans cette session après chaque modification.",
  "editor.start": "Commencer le suivi",
  "stop.title": "Arrêter « {{title}} » ?",
  "stop.description":
    "La règle est supprimée et les modifications suivantes sont ignorées. Le travail commencé continue et sa trace est conservée.",
  "conflict.edit":
    "Cette règle a changé pendant votre modification. Enregistrer à nouveau remplace ce changement.",
  "conflict.stop":
    "Cette règle a changé depuis son ouverture. Confirmez à nouveau pour l’arrêter quand même.",
  "conflict.rule":
    "La règle a changé entre-temps. La dernière version est affichée.",
  "said.saved": "Enregistré.",
  "said.stopped": "Suivi arrêté.",
  "history.paths_one": "{{path}} et {{count}} autre",
  "history.paths_many": "{{path}} et {{count}} autres",
  "history.paths_other": "{{path}} et {{count}} autres",
  "history.resync": "Tous les chemins revérifiés",
  "history.resync.sub": "Impossible de savoir quels fichiers avaient changé.",
  "history.unread": "Impossible de lire l’état de ce travail",
  "history.earlier": "Afficher les précédents",
  "run.pending": "En attente de démarrage",
  "run.running": "En cours",
  "run.waiting": "Réponse requise",
  "run.failed": "Échec",
  "run.timedOut": "Délai dépassé",
  "run.canceled": "Annulé",
  "run.lost": "Irrécupérable",
  "run.deleted": "Supprimé",
  "run.refused": "Non démarré",
  "rpcError.target_workspace": "La session utilise désormais un autre dossier.",
  "rpcError.target_project":
    "La session appartient désormais à un autre projet.",
} as const;
