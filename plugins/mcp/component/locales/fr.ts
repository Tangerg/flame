export const fr: Record<string, string> = {
  title: "Serveurs MCP",
  "mcp.search": "Rechercher des serveurs",
  "mcp.search.none": "Aucun serveur correspondant",
  "mcp.empty": "Aucun serveur MCP pour l’instant",
  "mcp.error.load": "Impossible de charger les serveurs",
  "mcp.group.user": "Serveurs ajoutés",
  "mcp.group.installation": "Serveurs de plugins",
  "mcp.add": "Ajouter un serveur",
  "mcp.add.more": "Autres façons d’ajouter un serveur",
  "mcp.edit": "Modifier « {{server}} »",
  "mcp.actions": "Plus d’actions pour {{server}}",
  "mcp.enable.aria": "Activer {{server}}",
  "mcp.reconnect": "Reconnecter",
  "mcp.said.added": "Serveur ajouté.",
  "mcp.said.saved": "Serveur enregistré.",
  "mcp.said.deleted": "Serveur supprimé.",
  "mcp.toolCount_one": "{{count}} outil",
  "mcp.toolCount_many": "{{count}} d’outils",
  "mcp.toolCount_other": "{{count}} outils",
  "mcp.status.connecting": "Connexion en cours…",
  "mcp.status.disconnected": "Déconnecté",
  "mcp.signIn": "Se connecter",
  "mcp.signIn.continue": "Terminez la connexion dans votre navigateur.",
  "mcp.signIn.open": "Ouvrir la page de connexion",
  "mcp.refused.changed":
    "Ce serveur a changé entre-temps. Vérifiez la dernière version et réessayez.",
  "mcp.tools.label": "Outils de {{server}}",
  "mcp.tools.name": "Outil",
  "mcp.tools.enabled": "Activé",
  "mcp.tools.enable.aria": "Activer {{tool}}",
  "mcp.tools.autoApprove": "Approbation automatique",
  "mcp.tools.autoApprove.aria": "Approuver automatiquement {{tool}}",
  "mcp.tools.unavailable": "Actuellement indisponible",
  "mcp.tools.nameConflict":
    "Disponible sous le nom {{name}}. Le nom court est aussi utilisé par {{sources}}.",
  "mcp.tools.empty": "Ce serveur ne propose aucun outil.",
  "mcp.tools.afterConnect":
    "Ses outils apparaissent ici une fois la connexion établie.",
  "mcp.error.loadTools": "Impossible de charger les outils",
  "mcp.error.loadAutoApproveRules":
    "Impossible de charger les règles d’approbation automatique",
  "mcp.form.name": "Nom",
  "mcp.form.name.missing": "Saisissez un nom.",
  "mcp.form.name.invalid":
    "Utilisez jusqu’à 32 lettres minuscules, chiffres, points, tirets bas ou tirets, en commençant par une lettre ou un chiffre.",
  "mcp.form.transport": "Connexion",
  "mcp.transport.http": "HTTP",
  "mcp.transport.stdio": "Programme local",
  "mcp.form.url": "URL",
  "mcp.form.url.missing":
    "Saisissez une adresse qui commence par http:// ou https://.",
  "mcp.form.authorization": "En-tête Authorization",
  "mcp.form.authorization.retargeted":
    "L’URL a changé. Saisissez de nouveau la valeur ou retirez-la.",
  "mcp.form.headers": "Autres en-têtes de requête",
  "mcp.form.headers.add": "Ajouter un en-tête",
  "mcp.form.headers.missing": "Saisissez un nom pour chaque en-tête.",
  "mcp.form.headers.invalid":
    "Chaque en-tête doit avoir un nom distinct. Authorization a son propre champ.",
  "mcp.form.headers.retargeted":
    "L’URL a changé. Saisissez de nouveau ces valeurs ou retirez-les.",
  "mcp.form.secret.stored": "Enregistré ; vide, il reste inchangé",
  "mcp.form.secret.removed": "Retiré à l’enregistrement",
  "mcp.form.secret.keep": "Conserver",
  "mcp.form.secret.remove": "Retirer",
  "mcp.form.rows.name": "Nom",
  "mcp.form.rows.value": "Valeur",
  "mcp.form.rows.remove": "Retirer la ligne",
  "mcp.form.launch": "Paramètres de lancement",
  "mcp.form.launch.hidden":
    "Les arguments et variables enregistrés ne sont plus affichés. Pour les modifier, saisissez-les de nouveau.",
  "mcp.form.launch.replaced":
    "L’enregistrement les remplace par votre saisie ci-dessous.",
  "mcp.form.launch.change": "Modifier",
  "mcp.form.launch.keep": "Conserver l’existant",
  "mcp.form.executable": "Programme",
  "mcp.form.executable.choose": "Choisir un programme",
  "mcp.form.executable.none":
    "Aucun programme n’est activé dans la configuration du Runtime.",
  "mcp.form.executable.missing": "Choisissez un programme.",
  "mcp.form.workspace": "Dossier",
  "mcp.form.workspace.default": "Aucun",
  "mcp.form.args": "Arguments",
  "mcp.form.args.add": "Ajouter un argument",
  "mcp.form.args.value": "Argument",
  "mcp.form.environment": "Variables d’environnement",
  "mcp.form.environment.add": "Ajouter une variable",
  "mcp.form.environment.missing": "Saisissez un nom pour chaque variable.",
  "mcp.form.environment.invalid":
    "Utilisez un nom différent pour chaque variable.",
  "mcp.form.environment.retargeted":
    "Les paramètres de lancement changent. Saisissez de nouveau ces valeurs ou retirez-les.",
  "mcp.form.description": "Description",
  "mcp.form.handshakeMs": "Délai de connexion (secondes)",
  "mcp.form.handshakeMs.missing": "Saisissez le nombre de secondes.",
  "mcp.form.handshakeMs.decrease": "Réduire le délai",
  "mcp.form.handshakeMs.increase": "Allonger le délai",
  "mcp.test": "Tester la connexion",
  "mcp.test.needsSaved":
    "Impossible de tester avant l’enregistrement : les valeurs enregistrées ne sont jamais relues. Le serveur se reconnecte ensuite tout seul.",
  "mcp.connectionOk": "Connexion OK",
  "mcp.testOutcome.timedOut":
    "Le test de connexion a expiré. Vérifiez le serveur et réessayez.",
  "mcp.testOutcome.failed":
    "Le serveur ne s’est pas connecté ou n’a pas fourni de liste d’outils valide. Vérifiez ses paramètres et réessayez.",
  "mcp.delete.title": "Supprimer « {{server}} » ?",
  "mcp.delete.body":
    "Ses outils sont aussi supprimés. Vous pourrez l’ajouter de nouveau plus tard.",
  "mcp.import": "Importer depuis JSON",
  "mcp.import.config": "Configuration JSON",
  "mcp.import.confirm": "Importer",
  "mcp.import.ok_one": "{{count}} serveur importé",
  "mcp.import.ok_many": "{{count}} de serveurs importés",
  "mcp.import.ok_other": "{{count}} serveurs importés",
  "mcp.import.partial_one": "{{count}} serveur sur {{total}} importé.",
  "mcp.import.partial_many": "{{count}} serveurs sur {{total}} importés.",
  "mcp.import.partial_other": "{{count}} serveurs sur {{total}} importés.",
  "mcp.import.invalidJson": "Saisissez un JSON valide.",
  "mcp.import.invalidShape":
    "Utilisez une configuration MCP valide avec un objet « mcpServers ».",
  "mcp.import.empty": "Ajoutez au moins un serveur sous « mcpServers ».",
  "mcp.import.invalidName":
    "« {{server}} » ne peut pas nommer un serveur. Utilisez jusqu’à 32 lettres minuscules, chiffres, points, tirets bas ou tirets, en commençant par une lettre ou un chiffre.",
  "mcp.import.unsupportedTransport":
    "Le « type » du serveur « {{server}} » n’est pas pris en charge. Utilisez « stdio » ou « http ».",
  "mcp.import.missingTransport":
    "Indiquez soit une commande, soit une URL pour le serveur « {{server}} », mais pas les deux.",
  "mcp.import.missingCommand":
    "Ajoutez une commande pour le serveur « {{server}} ».",
  "mcp.import.launch":
    "Choisissez un programme pour « {{server}} », et un dossier si la configuration indique un répertoire.",
  "mcp.import.missingUrl": "Ajoutez une URL pour le serveur « {{server}} ».",
  "mcp.import.headerConflict":
    "Le serveur « {{server}} » déclare « {{header}} » plusieurs fois. Gardez une seule déclaration.",
  "mcp.import.invalidTimeout":
    "Le « timeout » du serveur « {{server}} » doit être un nombre entier de millisecondes supérieur à 0.",
  "mcpStatus.mcp_authorization_required":
    "Ce serveur demande une connexion avant de pouvoir servir.",
  "mcpStatus.mcp_authorization_failed":
    "La connexion n’a pas abouti. Réessayez.",
  "mcpStatus.mcp_dial_failed":
    "Impossible de joindre ce serveur — vérifiez la commande ou l’URL et réessayez.",
  "mcpStatus.mcp_tool_discovery_failed":
    "Connecté, mais ce serveur n’a pas renvoyé de liste d’outils utilisable. Vérifiez le serveur et réessayez.",
  "mcpStatus.mcp_configuration_failed":
    "La configuration ou les identifiants enregistrés de ce serveur n’ont pas pu être utilisés. Vérifiez ses paramètres et réessayez.",
};
