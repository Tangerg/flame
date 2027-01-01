export const fr: Record<string, string> = {
  title: "Fournisseurs de modèles",
  "providers.search": "Rechercher un fournisseur ou un rôle de modèle",
  "providers.search.none": "Aucun fournisseur ni rôle de modèle trouvé",
  "providers.none": "Aucun plugin activé ne propose de fournisseur de modèles",
  "providers.unread": "Impossible de charger les fournisseurs",
  "providers.ready":
    "Un fournisseur est prêt. Fermez les paramètres pour revenir : votre brouillon est toujours là.",
  "providers.said.saved": "Enregistré.",
  "providers.said.disconnected": "Connexion supprimée.",
  "providers.refused.changed":
    "Ceci a changé entre-temps. Vérifiez la dernière version et réessayez.",
  "providers.group.configured": "Configurés",
  "providers.group.available": "Disponibles",
  "providers.group.plan": "Abonnements",
  "providers.group.unavailable": "Indisponibles",
  "providers.group.unavailable.note":
    "Plus aucun plugin activé ne les propose.",
  "providers.incomplete": "Configuration incomplète",
  "providers.connection.launch": "Issue de la configuration de Flame",
  "providers.connection.managed": "Clé gérée",
  "providers.enable.named": "Utiliser {{provider}}",
  "providers.actions": "Plus d’actions pour {{provider}}",
  "providers.connect": "Connecter",
  "providers.connect.named": "Connecter {{provider}}",
  "providers.signIn": "Se connecter",
  "providers.signIn.named": "Se connecter à {{provider}}",
  "providers.account": "Gérer le compte",
  "providers.edit.title": "Modifier la connexion {{provider}}",
  "providers.disconnect": "Supprimer la connexion",
  "providers.disconnect.named": "Supprimer la connexion {{provider}}",
  "providers.disconnect.title": "Supprimer la connexion {{provider}} ?",
  "providers.disconnect.saved":
    "Tout ce qui est enregistré est supprimé, y compris la clé API. Il vous la faudra pour vous reconnecter.",
  "providers.disconnect.managed":
    "Flame n’utilise plus la clé gérée ici. La clé elle-même est conservée.",
  "providers.disconnect.address": "L’URL de base enregistrée est supprimée.",
  "providers.group.plan.note":
    "Pour les conversations auxquelles vous participez, pas pour les tâches planifiées, les objectifs autonomes ni le modèle auxiliaire.",
  "providers.plan":
    "Seulement pour les conversations auxquelles vous participez.",
  "providers.test.unsupported":
    "Aucun test en lecture seule disponible. Aucune requête envoyée.",
  "providers.test.notEntitled":
    "Pas d’accès à l’abonnement. Vérifiez le forfait et l’espace de travail.",
  "providers.test.quotaExhausted":
    "Limite d’abonnement atteinte. Vérifiez la date de réinitialisation et les paramètres de dépassement.",
  "providers.goBalance":
    "Pour éviter des frais supplémentaires au-delà du quota, désactivez « Use balance » dans la console OpenCode. Cette option est activée par défaut pour Go Teams.",
  "providers.minimaxCredits":
    "Utilisez une clé d’abonnement M Plan (sk-cp-). Une fois le quota épuisé, MiniMax peut déduire des crédits achetés.",
  "providers.mimoKeys":
    "Choisissez le cluster indiqué dans la console MiMo. Seules les clés personnelles (tp-) peuvent être testées. Vous pouvez enregistrer et utiliser les clés d’équipe (ttp-) sans les tester.",
  "providers.nano":
    "Choisissez une clé « Subscription only ». Flame bloque les requêtes si la clé permet de dépenser le solde.",
  "providers.poe":
    "Poe peut utiliser les points inclus et achetés. Le test vérifie leur total.",
  "providers.ollama":
    "Le cloud peut utiliser des crédits payants. Vérifiez vos paramètres de facturation Ollama.",
  "providers.test": "Tester la connexion",
  "providers.test.again": "Tester à nouveau",
  "providers.test.running": "Test en cours…",
  "providers.test.previous": "Test de la connexion précédente",
  "providers.test.reachable": "Connexion établie",
  "providers.test.invalidCredentials": "Le fournisseur a refusé la clé API.",
  "providers.test.signedOut": "La connexion n’est plus valide.",
  "providers.test.notConfigured":
    "Le fournisseur n’est pas entièrement configuré ou est désactivé.",
  "providers.test.timedOut": "Le fournisseur n’a pas répondu à temps.",
  "providers.test.failed":
    "Le fournisseur est injoignable, ou il a refusé la requête de test.",
  "providers.test.unknown": "Le résultat du test est inconnu.",
  "providers.models.unread": "Impossible de charger ses modèles",
  "providers.form.apiKey": "Clé API",
  "providers.form.apiKey.saved":
    "Une clé est enregistrée. Laissez vide pour la conserver.",
  "providers.form.apiKey.managed":
    "Une clé gérée est utilisée. Laissez vide pour la conserver.",
  "providers.form.apiKey.launch":
    "La clé vient de la configuration de Flame. Une clé saisie ici la remplace.",
  "providers.form.apiKey.missing": "Saisissez une clé API.",
  "providers.form.apiKey.retargeted":
    "L’URL de base a changé. Saisissez de nouveau la clé API.",
  "providers.form.apiKey.refused":
    "Cette clé n’est pas utilisable. Vérifiez la clé et l’URL de base.",
  "providers.form.baseUrl": "URL de base",
  "providers.form.baseUrl.optional":
    "Nécessaire uniquement avec une passerelle ou un proxy.",
  "providers.form.baseUrl.version":
    "Saisissez l’adresse complète de l’API, avec son chemin de version comme /v1.",
  "providers.form.baseUrl.mount":
    "N’ajoutez pas {{suffix}} : il est ajouté à chaque requête.",
  "providers.form.baseUrl.sends": "Les requêtes sont envoyées à {{address}}.",
  "providers.form.baseUrl.suffix": "L’adresse doit se terminer par {{suffix}}.",
  "providers.form.baseUrl.missing": "Saisissez l’URL de base.",
  "providers.form.baseUrl.invalid":
    "Saisissez une adresse qui commence par http:// ou https://, sans identifiant, requête ni fragment.",
  "providers.roles": "Rôles des modèles",
  "providers.role.unread": "Chargement impossible",
  "providers.role.off":
    "Ce modèle est inutilisable : son fournisseur n’est pas connecté ou est désactivé.",
  "providers.role.unlisted": "Le fournisseur ne liste pas ce modèle.",
  "providers.utility": "Modèle utilitaire",
  "providers.utility.use":
    "Pour les résumés, les titres et l’extraction de faits.",
  "providers.utility.unset": "Modèle par défaut de Runtime",
  "providers.embedding": "Modèle d’embedding",
  "providers.embedding.use":
    "Permet d’ajouter et de rechercher des sources du projet et de retrouver les souvenirs associés.",
  "providers.embedding.unset": "Désactivé",
  "providers.embedding.custom": "Personnaliser…",
  "providers.embedding.customTitle": "Personnaliser le modèle d’embedding",
  "providers.embedding.provider": "Fournisseur",
  "providers.embedding.choose": "Choisir un fournisseur",
  "providers.embedding.name": "Identifiant du modèle ou nom du déploiement",
  "providers.embedding.invalid":
    "Saisissez un nom de {{limit}} caractères maximum, sans espaces ni caractères invisibles.",
  "providers.embedding.byName": "Nom du modèle requis",
  "providers.embedding.unavailable":
    "Ce fournisseur ne propose plus de modèles d’embedding.",
  "providers.embedding.none":
    "Connectez ou activez un fournisseur de modèles d’embedding.",
};
