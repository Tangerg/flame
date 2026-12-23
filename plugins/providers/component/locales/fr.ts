export const fr: Record<string, string> = {
  "providers.unavailable": "Fournisseur indisponible",
  "providers.connection.remove": "Supprimer la connexion enregistrée",
  "providers.connection.remove.title": "Supprimer la connexion enregistrée ?",
  "providers.connection.remove.body":
    "Flame supprimera l’URL de base et la clé API enregistrées pour {{provider}}.",
  "providers.connection.removed": "Connexion enregistrée supprimée.",
  "providers.apiKey.replace": "Remplacer la clé API…",
  "providers.apiKey.clear": "Supprimer la clé enregistrée",
  "providers.apiKey.clear.title": "Supprimer la clé enregistrée ?",
  "providers.apiKey.clear.body":
    "{{provider}} perd sa clé API enregistrée. Vous devrez la recoller pour vous reconnecter.",
  "providers.apiKey.aria": "Clé API {{provider}}",
  "providers.baseUrl.mount":
    "Saisissez le chemin de la passerelle. Le SDK ajoute {{suffix}}.",
  "providers.baseUrl.apiBase":
    "Saisissez la base complète de l’API, avec le chemin de version de la passerelle.",
  "providers.baseUrl.appends":
    "Le SDK ajoute {{suffix}}. Le chemin de l’API est {{path}}.",
  "providers.baseUrl.suffix": "Le chemin doit se terminer par {{suffix}}.",
  "providers.baseUrl.invalid":
    "Saisissez une URL HTTP(S) sans identifiants, paramètres ni fragment.",
  "providers.baseUrl.aria": "URL de base {{provider}}",
  "providers.key": "Clé API configurée",
  "providers.testOutcome.unknown":
    "Le résultat du test de connexion est inconnu.",
  "providers.save": "Enregistrer",
  "providers.saving": "Enregistrement…",
  "providers.test": "Tester",
  "providers.testing": "Test en cours…",
  "providers.connectionOk": "Connexion OK",
  "providers.models.error": "Impossible de charger les modèles.",
  "providers.filter": "Rechercher des fournisseurs…",
  "providers.filter.clear": "Effacer la recherche de fournisseurs",
  "providers.filter.empty": "Aucun fournisseur ne correspond à « {{query}} ».",
  "providers.configured": "Fournisseurs configurés",
  "providers.available": "Fournisseurs à ajouter",
  "providers.empty": "Aucun fournisseur",
  "providers.empty.sub":
    "Le Runtime ne signale aucun fournisseur LLM pris en charge.",
  "providers.managed": "Gérée",
  "providers.unlink": "Dissocier la clé gérée",
  "providers.unlink.title": "Dissocier la clé gérée ?",
  "providers.unlink.body":
    "La référence sera retirée de {{provider}}. La clé gérée sera conservée.",
  "providers.fromEnv": "Depuis l’environnement",
  "providers.utility.title": "Modèle utilitaire",
  "providers.utility.desc":
    "Modèle pour les résumés, titres et extractions de faits.",
  "providers.utility.main": "Utiliser le modèle par défaut de Runtime",
  "providers.embedding.title": "Modèle d’embedding",
  "providers.embedding.desc":
    "Améliore le classement de la mémoire de l’agent.",
  "providers.embedding.off": "Désactivé",
  "providers.embedding.none":
    "Ajoutez un fournisseur compatible avec les embeddings, comme OpenAI.",
  "providers.testOutcome.notConfigured":
    "Terminez d’abord la configuration du fournisseur.",
  "providers.testOutcome.failed":
    "Le fournisseur était injoignable, ou il a refusé la requête de test.",
  "providers.apiKey.label": "Clé API",
  "providers.baseUrl.label": "URL de base",
  "providers.baseUrl.labelRequired": "URL de base · requise",
  "providers.baseUrl.required":
    "Ce fournisseur a besoin d’une URL de base pour être enregistré.",
  "providers.saveAndTest": "Enregistrer et tester",
  "providers.saved": "Enregistré",
  "providers.role.loadError":
    "Impossible de charger ce paramètre : sa valeur actuelle est inconnue.",
  "providers.role.stale":
    "Dernière valeur connue affichée — l’actualisation a échoué.",
  "providers.notConfigured": "Non configuré",
  "providers.role.unlisted":
    "Le modèle actuel ne figure pas dans le catalogue.",
  "providers.setup.done":
    "Un fournisseur est prêt. Fermez les paramètres pour revenir : votre brouillon est toujours là.",
  "providers.roles.heading": "Rôles des modèles",
  "rpcError.invalid_credentials":
    "Le fournisseur a rejeté la clé API — vérifiez-la dans les paramètres du fournisseur.",
  "rpcError.timeout":
    "La requête au fournisseur de modèle a expiré — vérifiez votre connexion et réessayez.",
  title: "Fournisseurs de modèles",
  cancel: "Annuler",
  reading: "Chargement…",
  refresh: "Actualiser",
  retry: "Réessayer",
  "command.uncertain":
    "Le résultat de la commande d’origine n’est pas confirmé. Rapprochez-le avant d’émettre une autre commande ou de changer de catalogue.",
  "command.reconcile": "Rapprocher la commande d’origine",
  "command.confirmed": "Résultat d’origine confirmé",
  "read.retained": "La dernière lecture acceptée est conservée.",
  close: "Fermer",
  "providers.embedding.noPreset":
    "Aucun modèle de plongement prédéfini n’est disponible pour les fournisseurs configurés.",
};
