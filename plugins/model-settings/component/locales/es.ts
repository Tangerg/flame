export const es: Record<string, string> = {
  title: "Proveedores de modelos",
  "providers.search": "Buscar proveedores o funciones de modelo",
  "providers.search.none":
    "No se encontraron proveedores ni funciones de modelo",
  "providers.none": "Ningún plugin activado ofrece proveedores de modelos",
  "providers.unread": "No se pudieron cargar los proveedores",
  "providers.ready":
    "Hay un proveedor listo. Cierra Ajustes para volver: tu borrador sigue ahí.",
  "providers.said.saved": "Guardado.",
  "providers.said.disconnected": "Conexión eliminada.",
  "providers.refused.changed":
    "Esto cambió entretanto. Revisa la versión más reciente e inténtalo de nuevo.",
  "providers.group.configured": "Configurados",
  "providers.group.available": "Disponibles",
  "providers.group.plan": "Planes de suscripción",
  "providers.group.unavailable": "No disponibles",
  "providers.group.unavailable.note": "Ningún plugin activado los ofrece ya.",
  "providers.incomplete": "Configuración incompleta",
  "providers.connection.launch": "De la configuración de Flame",
  "providers.connection.managed": "Clave gestionada",
  "providers.enable.named": "Usar {{provider}}",
  "providers.actions": "Más acciones para {{provider}}",
  "providers.connect": "Conectar",
  "providers.connect.named": "Conectar {{provider}}",
  "providers.signIn": "Iniciar sesión",
  "providers.signIn.named": "Iniciar sesión en {{provider}}",
  "providers.account": "Gestionar la cuenta",
  "providers.edit.title": "Editar la conexión de {{provider}}",
  "providers.disconnect": "Eliminar conexión",
  "providers.disconnect.named": "Eliminar la conexión de {{provider}}",
  "providers.disconnect.title": "¿Eliminar la conexión de {{provider}}?",
  "providers.disconnect.saved":
    "Se elimina todo lo guardado, incluida la clave de API. La necesitarás para volver a conectar.",
  "providers.disconnect.managed":
    "Flame deja de usar aquí la clave gestionada. La clave en sí se conserva.",
  "providers.disconnect.address": "Se elimina la URL base guardada.",
  "providers.group.plan.note":
    "Para conversaciones en las que participas, no para tareas programadas, objetivos que avanzan solos ni el modelo auxiliar.",
  "providers.plan": "Solo para conversaciones en las que participas.",
  "providers.test.unsupported":
    "No hay una prueba de solo lectura disponible. No se envió ninguna solicitud.",
  "providers.test.notEntitled":
    "No hay acceso a la suscripción. Revisa el plan y el espacio de trabajo.",
  "providers.test.quotaExhausted":
    "Se alcanzó un límite de la suscripción. Revisa cuándo se restablece y los ajustes de cobro por exceso.",
  "providers.goBalance":
    "Desactiva «Use balance» en la consola de OpenCode para evitar cargos adicionales al alcanzar el límite. Go Teams lo activa de forma predeterminada.",
  "providers.minimaxCredits":
    "Usa una clave de suscripción de M Plan (sk-cp-). MiniMax puede descontar créditos comprados al agotarse la cuota.",
  "providers.mimoKeys":
    "Elige el clúster que aparece en la consola de MiMo. Solo se pueden probar las claves personales (tp-). Puedes guardar y usar las de equipo (ttp-) sin probarlas.",
  "providers.nano":
    "Usa una clave «Subscription only». Flame bloquea las solicitudes si se permite gastar saldo.",
  "providers.poe":
    "Poe puede consumir puntos incluidos y comprados. La prueba comprueba el total.",
  "providers.ollama":
    "La nube puede consumir créditos de pago. Revisa la facturación de Ollama.",
  "providers.test": "Probar conexión",
  "providers.test.again": "Probar de nuevo",
  "providers.test.running": "Probando…",
  "providers.test.previous": "Prueba de la conexión anterior",
  "providers.test.reachable": "Conexión correcta",
  "providers.test.invalidCredentials": "El proveedor rechazó la clave de API.",
  "providers.test.signedOut": "La sesión ya no es válida.",
  "providers.test.notConfigured":
    "El proveedor no está bien configurado o está desactivado.",
  "providers.test.timedOut": "El proveedor no respondió a tiempo.",
  "providers.test.failed":
    "No se pudo contactar con el proveedor, o rechazó la petición de prueba.",
  "providers.test.unknown": "Se desconoce el resultado de la prueba.",
  "providers.models.unread": "No se pudieron cargar sus modelos",
  "providers.form.apiKey": "Clave de API",
  "providers.form.apiKey.saved":
    "Hay una clave guardada. Déjalo vacío para conservarla.",
  "providers.form.apiKey.managed":
    "Se usa una clave gestionada. Déjalo vacío para conservarla.",
  "providers.form.apiKey.launch":
    "La clave viene de la configuración de Flame. Si escribes otra aquí, se usará esa.",
  "providers.form.apiKey.missing": "Escribe una clave de API.",
  "providers.form.apiKey.retargeted":
    "La URL base cambió. Vuelve a escribir la clave de API.",
  "providers.form.apiKey.refused":
    "Esta clave no se puede usar. Revisa la clave y la URL base.",
  "providers.form.baseUrl": "URL base",
  "providers.form.baseUrl.optional":
    "Solo hace falta con una pasarela o un proxy.",
  "providers.form.baseUrl.version":
    "Escribe la dirección completa de la API, con su ruta de versión, como /v1.",
  "providers.form.baseUrl.mount":
    "No incluyas {{suffix}}: se añade a cada petición.",
  "providers.form.baseUrl.sends": "Las peticiones se envían a {{address}}.",
  "providers.form.baseUrl.suffix": "La dirección debe terminar en {{suffix}}.",
  "providers.form.baseUrl.missing": "Escribe la URL base.",
  "providers.form.baseUrl.invalid":
    "Escribe una dirección que empiece por http:// o https://, sin usuario, consulta ni fragmento.",
  "providers.roles": "Funciones de modelo",
  "providers.role.unread": "No se pudo cargar",
  "providers.role.off":
    "Este modelo no se puede usar: su proveedor no está conectado o está desactivado.",
  "providers.role.unlisted": "El proveedor no incluye este modelo en su lista.",
  "providers.utility": "Modelo auxiliar",
  "providers.utility.use": "Para resúmenes, títulos y extracción de hechos.",
  "providers.utility.unset": "Modelo predeterminado de Runtime",
  "providers.embedding": "Modelo de embeddings",
  "providers.embedding.use":
    "Para añadir y buscar fuentes del proyecto y encontrar recuerdos relacionados.",
  "providers.embedding.unset": "Desactivado",
  "providers.embedding.custom": "Personalizar…",
  "providers.embedding.customTitle": "Personalizar modelo de embeddings",
  "providers.embedding.provider": "Proveedor",
  "providers.embedding.choose": "Elige un proveedor",
  "providers.embedding.name": "ID del modelo o nombre de implementación",
  "providers.embedding.invalid":
    "Escribe un nombre de hasta {{limit}} caracteres sin espacios ni caracteres invisibles.",
  "providers.embedding.byName": "Requiere un nombre de modelo",
  "providers.embedding.unavailable": "Este proveedor ya no ofrece embeddings.",
  "providers.embedding.none":
    "Conecta o activa un proveedor que ofrezca embeddings.",
};
