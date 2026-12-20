export const fr: Record<string, string> = {
  "mcp.tools.nameConflict":
    "Disponible sous le nom {{name}}. Le nom court est aussi utilisé par {{sources}}.",
  "mcp.add": "Ajouter un serveur",
  "mcp.save": "Enregistrer",
  "mcp.saving": "Enregistrement…",
  "mcp.delete": "Supprimer",
  "mcp.delete.title": "Supprimer ce serveur ?",
  "mcp.delete.body":
    "« {{server}} » et ses outils sont supprimés. Vous pourrez l’ajouter de nouveau plus tard.",
  "mcp.test": "Tester la connexion",
  "mcp.testing": "Test de connexion en cours…",
  "mcp.connectionOk": "Connexion OK",
  "mcp.toolCount_one": "{{count}} outil",
  "mcp.toolCount_many": "{{count}} d’outils",
  "mcp.toolCount_other": "{{count}} outils",
  "mcp.empty": "Aucun serveur MCP",
  "mcp.filter": "Rechercher par nom de serveur",
  "mcp.filter.clear": "Effacer la recherche de serveurs",
  "mcp.filter.empty": "Aucun serveur ne correspond à la recherche",
  "mcp.group.user": "Serveurs ajoutés",
  "mcp.group.plugin": "Serveurs de modules complémentaires",
  "mcp.enable.aria": "Activer {{server}}",
  "mcp.edit": "Modifier {{server}}",
  "mcp.transport.stdio": "stdio",
  "mcp.transport.http": "Streamable HTTP",
  "mcp.signIn": "Se connecter",
  "mcp.signingIn": "Connexion…",
  "mcp.signIn.unconfirmed":
    "Le résultat de la dernière connexion n’a pas pu être confirmé après le redémarrage.",
  "mcp.signIn.aria": "Se connecter à {{server}}",
  "mcp.signingIn.aria": "Connexion à {{server}}…",
  "mcp.reconnect": "Reconnecter",
  "mcp.reconnect.aria": "Reconnecter {{server}}",
  "mcp.status.ready": "Connecté",
  "mcp.status.disabled": "Désactivé",
  "mcp.status.disconnected": "Déconnecté",
  "mcp.status.connecting": "Connexion en cours…",
  "mcp.status.failed": "Échec de la connexion",
  "mcp.status.authorizationRequired": "Connexion requise",
  "mcp.form.name.aria": "Nom du serveur",
  "mcp.form.transport.aria": "Transport",
  "mcp.form.args": "Arguments",
  "mcp.form.args.add": "Ajouter un argument",
  "mcp.form.args.value": "Argument",
  "mcp.form.env": "Variables d’environnement",
  "mcp.form.env.add": "Ajouter une variable",
  "mcp.form.env.invalid": "Utilisez un nom différent pour chaque variable.",
  "mcp.form.env.clear": "Supprimer l’environnement enregistré",
  "mcp.form.env.targetChanged":
    "La cible du processus a changé. Saisissez un nouvel environnement ou supprimez les valeurs enregistrées.",
  "mcp.form.url.aria": "URL du serveur",
  "mcp.form.auth.placeholder": "Jeton d’autorisation (facultatif)",
  "mcp.form.auth.keep": "Laissez vide pour conserver le jeton enregistré",
  "mcp.form.auth.clear": "Supprimer l’autorisation enregistrée",
  "mcp.form.auth.originChanged":
    "L’origine du point de terminaison a changé. Saisissez une nouvelle autorisation ou supprimez la valeur enregistrée.",
  "mcp.form.auth.aria": "Jeton d’autorisation",
  "mcp.form.headers": "En-têtes de requête",
  "mcp.form.headers.add": "Ajouter un en-tête",
  "mcp.form.headers.invalid":
    "Utilisez un nom différent pour chaque en-tête de requête.",
  "mcp.form.headers.clear": "Supprimer les en-têtes enregistrés",
  "mcp.form.headers.originChanged":
    "L’origine du point de terminaison a changé. Saisissez de nouveaux en-têtes ou supprimez les valeurs enregistrées.",
  "mcp.form.rows.name": "Nom",
  "mcp.form.rows.value": "Valeur",
  "mcp.form.rows.remove": "Retirer la ligne",
  "mcp.form.rows.replace": "Remplacer les valeurs enregistrées",
  "mcp.form.description.aria": "Description",
  "mcp.import": "Importer depuis JSON",
  "mcp.import.confirm": "Importer",
  "mcp.importing": "Import en cours…",
  "mcp.import.ok_one": "{{count}} serveur importé",
  "mcp.import.ok_many": "{{count}} de serveurs importés",
  "mcp.import.ok_other": "{{count}} serveurs importés",
  "mcp.import.partial_one": "{{count}} serveur sur {{total}} importé.",
  "mcp.import.partial_many": "{{count}} serveurs sur {{total}} importés.",
  "mcp.import.partial_other": "{{count}} serveurs sur {{total}} importés.",
  "mcp.import.invalidJson": "Saisissez un JSON valide.",
  "mcp.import.invalidShape":
    "Utilisez une configuration MCP valide avec un objet « mcpServers ».",
  "mcp.import.invalidName":
    "Le nom du serveur « {{server}} » ne respecte pas les règles du Runtime. Modifiez la clé et réessayez.",
  "mcp.import.missingTransport":
    "Indiquez soit une commande, soit une URL pour le serveur « {{server}} », mais pas les deux.",
  "mcp.import.missingCommand":
    "Ajoutez une commande pour le serveur « {{server}} ».",
  "mcp.import.missingUrl": "Ajoutez une URL pour le serveur « {{server}} ».",
  "mcp.import.empty": "Ajoutez au moins un serveur sous « mcpServers ».",
  "mcp.tools.enabled": "Activé",
  "mcp.tools.autoApprove": "Approbation automatique",
  "mcp.tools.enableToView": "Activez ce serveur pour afficher ses outils.",
  "mcp.tools.empty": "Ce serveur n’expose aucun outil",
  "mcp.tools.enable.aria": "Activer {{tool}}",
  "mcp.tools.autoApprove.aria": "Approuver automatiquement {{tool}}",
  "mcp.error.loadTools": "Impossible de charger les outils",
  "mcp.error.loadAutoApproveRules":
    "Impossible de charger les règles d’approbation automatique",
  "mcp.testOutcome.timedOut":
    "Le test de connexion a expiré. Vérifiez le serveur et le délai de négociation.",
  "mcp.testOutcome.failed":
    "Le serveur ne s’est pas connecté ou n’a pas fourni de liste d’outils valide. Vérifiez ses paramètres et réessayez.",
  "mcp.import.config": "Configuration JSON",
  "mcpStatus.mcp_authorization_required":
    "Ce serveur demande une connexion avant de pouvoir servir.",
  "mcpStatus.mcp_authorization_failed":
    "La connexion n’a pas abouti. Réessayez.",
  "mcpStatus.mcp_tool_discovery_failed":
    "Connecté, mais ce serveur n’a pas renvoyé de liste d’outils utilisable. Vérifiez le serveur et réessayez.",
  "mcpStatus.mcp_configuration_failed":
    "La configuration ou les identifiants enregistrés de ce serveur n’ont pas pu être utilisés. Vérifiez ses paramètres et réessayez.",
  "mcpStatus.mcp_dial_failed":
    "Impossible de joindre ce serveur — vérifiez la commande ou l’URL et réessayez.",
  "common.cancel": "Annuler",
  "common.close": "Fermer",
  "command.uncertain":
    "Le résultat de la commande d’origine n’est pas confirmé. Rapprochez-le avant d’émettre une autre commande ou de changer de catalogue.",
  "command.reconcile": "Rapprocher la commande d’origine",
  "command.confirmed": "Résultat d’origine confirmé",
  "read.retained": "La dernière lecture acceptée est conservée.",
  "mcp.import.unsupportedTransport":
    "Le « type » du serveur « {{server}} » n’est pas pris en charge. Utilisez « stdio » ou « http ».",
  "mcp.import.headerConflict":
    "Le serveur « {{server}} » déclare « {{header}} » plusieurs fois. Gardez une seule déclaration.",
  title: "Serveurs MCP",
  retry: "Réessayer",
  refresh: "Actualiser",
  reading: "Chargement…",
  "mcp.form.program": "Programme autorisé",
  "mcp.form.program.none":
    "Aucun programme n’est activé dans la configuration du Runtime.",
  "mcp.form.program.choose": "Choisir un programme",
  "mcp.form.workspace": "Espace de travail",
  "mcp.form.workspace.default": "Aucun espace de travail",
  "mcp.form.args.replace": "Remplacer les arguments enregistrés",
  "mcp.form.args.required":
    "Saisissez à nouveau les arguments masqués pour modifier le démarrage.",
  "mcp.form.clearFirst":
    "Supprimez les identifiants enregistrés avant de changer de transport.",
  "mcp.form.timeout": "Délai de négociation (ms)",
  "mcp.form.timeout.invalid": "Saisissez un entier de 1 à {{maximum}} ms.",
  "mcp.import.launch":
    "Choisissez un programme autorisé pour {{server}} et un espace de travail si un dossier est indiqué.",
  "mcp.tools.unavailable": "Actuellement indisponible",
  "mcp.import.invalidTimeout":
    "{{server}} · Saisissez un entier de 1 à {{maximum}} ms.",
};
