export const es: Record<string, string> = {
  "mcp.tools.nameConflict":
    "Disponible como {{name}}. {{sources}} también usa el nombre corto.",
  "mcp.add": "Añadir servidor",
  "mcp.save": "Guardar",
  "mcp.saving": "Guardando…",
  "mcp.delete": "Eliminar",
  "mcp.delete.title": "¿Eliminar este servidor?",
  "mcp.delete.body":
    "«{{server}}» y sus herramientas se eliminan. Puedes volver a añadirlo más tarde.",
  "mcp.test": "Probar conexión",
  "mcp.testing": "Probando la conexión…",
  "mcp.connectionOk": "Conexión correcta",
  "mcp.toolCount_one": "{{count}} herramienta",
  "mcp.toolCount_many": "{{count}} herramientas",
  "mcp.toolCount_other": "{{count}} herramientas",
  "mcp.empty": "No hay servidores MCP",
  "mcp.filter": "Buscar servidores por nombre",
  "mcp.filter.clear": "Borrar búsqueda de servidores",
  "mcp.filter.empty": "No hay servidores que coincidan con la búsqueda",
  "mcp.group.user": "Servidores añadidos",
  "mcp.group.plugin": "Servidores de complementos",
  "mcp.enable.aria": "Activar {{server}}",
  "mcp.edit": "Editar {{server}}",
  "mcp.transport.stdio": "stdio",
  "mcp.transport.http": "Streamable HTTP",
  "mcp.signIn": "Iniciar sesión",
  "mcp.signingIn": "Iniciando sesión…",
  "mcp.signIn.unconfirmed":
    "No se pudo confirmar el resultado del último inicio de sesión tras reiniciar.",
  "mcp.signIn.aria": "Iniciar sesión en {{server}}",
  "mcp.signingIn.aria": "Iniciando sesión en {{server}}…",
  "mcp.reconnect": "Reconectar",
  "mcp.reconnect.aria": "Reconectar {{server}}",
  "mcp.status.ready": "Conectado",
  "mcp.status.disabled": "Desactivado",
  "mcp.status.disconnected": "Desconectado",
  "mcp.status.connecting": "Conectando…",
  "mcp.status.failed": "Error de conexión",
  "mcp.status.authorizationRequired": "Inicio de sesión necesario",
  "mcp.form.name.aria": "Nombre del servidor",
  "mcp.form.transport.aria": "Transporte",
  "mcp.form.args": "Argumentos",
  "mcp.form.args.add": "Añadir argumento",
  "mcp.form.args.value": "Argumento",
  "mcp.form.env": "Variables de entorno",
  "mcp.form.env.add": "Añadir variable",
  "mcp.form.env.invalid": "Usa un nombre distinto para cada variable.",
  "mcp.form.env.clear": "Eliminar el entorno guardado",
  "mcp.form.env.targetChanged":
    "El destino del proceso cambió. Introduce un entorno nuevo o elimina los valores guardados.",
  "mcp.form.url.aria": "URL del servidor",
  "mcp.form.auth.placeholder": "Token de autorización (opcional)",
  "mcp.form.auth.keep": "Déjalo en blanco para conservar el token guardado",
  "mcp.form.auth.clear": "Eliminar la autorización guardada",
  "mcp.form.auth.originChanged":
    "El origen del endpoint cambió. Introduce una autorización nueva o elimina el valor guardado.",
  "mcp.form.auth.aria": "Token de autorización",
  "mcp.form.headers": "Cabeceras de solicitud",
  "mcp.form.headers.add": "Añadir cabecera",
  "mcp.form.headers.invalid":
    "Usa un nombre distinto para cada cabecera de solicitud.",
  "mcp.form.headers.clear": "Eliminar las cabeceras guardadas",
  "mcp.form.headers.originChanged":
    "El origen del endpoint cambió. Introduce cabeceras nuevas o elimina los valores guardados.",
  "mcp.form.rows.name": "Nombre",
  "mcp.form.rows.value": "Valor",
  "mcp.form.rows.remove": "Quitar fila",
  "mcp.form.rows.replace": "Reemplazar valores guardados",
  "mcp.form.description.aria": "Descripción",
  "mcp.import": "Importar desde JSON",
  "mcp.import.confirm": "Importar",
  "mcp.importing": "Importando…",
  "mcp.import.ok_one": "{{count}} servidor importado",
  "mcp.import.ok_many": "{{count}} de servidores importados",
  "mcp.import.ok_other": "{{count}} servidores importados",
  "mcp.import.partial_one": "Se importó {{count}} de {{total}} servidores.",
  "mcp.import.partial_many": "Se importaron {{count}} de {{total}} servidores.",
  "mcp.import.partial_other":
    "Se importaron {{count}} de {{total}} servidores.",
  "mcp.import.invalidJson": "Introduce un JSON válido.",
  "mcp.import.missingTransport":
    "Indica un comando o una URL para el servidor «{{server}}», pero no ambos.",
  "mcp.tools.enabled": "Activada",
  "mcp.tools.autoApprove": "Aprobar automáticamente",
  "mcp.tools.enableToView": "Activa este servidor para ver sus herramientas.",
  "mcp.tools.empty": "Este servidor no expone herramientas",
  "mcp.tools.enable.aria": "Activar {{tool}}",
  "mcp.tools.autoApprove.aria": "Aprobar automáticamente {{tool}}",
  "mcp.error.loadTools": "No se pudieron cargar las herramientas",
  "mcp.error.loadAutoApproveRules":
    "No se pudieron cargar las reglas de aprobación automática",
  "mcp.testOutcome.timedOut":
    "La prueba de conexión superó el tiempo límite. Revisa el servidor y el tiempo de espera de la negociación.",
  "mcp.testOutcome.failed":
    "El servidor no se conectó o no ofreció una lista de herramientas válida. Revisa su configuración y vuelve a intentarlo.",
  "mcp.import.config": "Configuración JSON",
  "mcpStatus.mcp_authorization_required":
    "Este servidor requiere que inicies sesión antes de usarlo.",
  "mcpStatus.mcp_authorization_failed":
    "No se completó el inicio de sesión. Inténtalo de nuevo.",
  "mcpStatus.mcp_tool_discovery_failed":
    "Conectado, pero este servidor no devolvió una lista de herramientas utilizable. Revisa el servidor y vuelve a intentarlo.",
  "mcpStatus.mcp_configuration_failed":
    "No se pudo usar la configuración ni las credenciales guardadas de este servidor. Revisa sus ajustes y vuelve a intentarlo.",
  "mcpStatus.mcp_dial_failed":
    "No se pudo conectar con este servidor — revisa el comando o la URL y reinténtalo.",
  "common.cancel": "Cancelar",
  "common.close": "Cerrar",
  "command.uncertain":
    "El resultado del comando original no está confirmado. Concílialo antes de emitir otro comando o cambiar de catálogo.",
  "command.reconcile": "Conciliar el comando original",
  "command.confirmed": "Resultado original confirmado",
  "read.retained": "Se conserva la última lectura aceptada.",
  "mcp.import.invalidName":
    "El nombre del servidor «{{server}}» no cumple las reglas de Runtime. Corrige la clave y vuelve a intentarlo.",
  "mcp.import.unsupportedTransport":
    "El «type» del servidor «{{server}}» no está admitido. Usa «stdio» o «http».",
  "mcp.import.headerConflict":
    "El servidor «{{server}}» declara «{{header}}» más de una vez. Conserva una sola declaración.",
  title: "Servidores MCP",
  retry: "Reintentar",
  refresh: "Actualizar",
  reading: "Cargando…",
  "mcp.import.invalidShape":
    "Usa una configuración MCP válida con un objeto «mcpServers».",
  "mcp.import.empty": "Añade al menos un servidor en «mcpServers».",
  "mcp.import.missingCommand":
    "Añade un comando para el servidor «{{server}}».",
  "mcp.import.missingUrl": "Añade una URL para el servidor «{{server}}».",
  "mcp.form.program": "Programa permitido",
  "mcp.form.program.none":
    "No hay programas habilitados en la configuración de Runtime.",
  "mcp.form.program.choose": "Elegir programa",
  "mcp.form.workspace": "Espacio de trabajo",
  "mcp.form.workspace.default": "Sin espacio de trabajo",
  "mcp.form.args.replace": "Sustituir argumentos guardados",
  "mcp.form.args.required":
    "Vuelve a introducir los argumentos ocultos para cambiar el inicio.",
  "mcp.form.clearFirst":
    "Elimina las credenciales guardadas antes de cambiar el transporte.",
  "mcp.form.timeout": "Tiempo de espera inicial (ms)",
  "mcp.form.timeout.invalid":
    "Introduce un número entero entre 1 y {{maximum}} ms.",
  "mcp.import.launch":
    "Elige un programa permitido para {{server}} y un espacio de trabajo si se indica un directorio.",
  "mcp.tools.unavailable": "No disponible por ahora",
  "mcp.import.invalidTimeout":
    "{{server}} · Introduce un número entero entre 1 y {{maximum}} ms.",
};
