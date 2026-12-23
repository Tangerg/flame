export const es: Record<string, string> = {
  "providers.unavailable": "Proveedor no disponible",
  "providers.connection.remove": "Quitar conexión guardada",
  "providers.connection.remove.title": "¿Quitar la conexión guardada?",
  "providers.connection.remove.body":
    "Flame eliminará la URL base y la clave de API guardadas para {{provider}}.",
  "providers.connection.removed": "Se quitó la conexión guardada.",
  "providers.apiKey.replace": "Reemplazar clave de API…",
  "providers.apiKey.clear": "Quitar clave guardada",
  "providers.apiKey.clear.title": "¿Quitar la clave guardada?",
  "providers.apiKey.clear.body":
    "{{provider}} pierde su clave de API guardada. Tendrás que volver a pegarla para reconectar.",
  "providers.apiKey.aria": "Clave de API de {{provider}}",
  "providers.baseUrl.mount":
    "Introduce la ruta de la pasarela. El SDK añade {{suffix}}.",
  "providers.baseUrl.apiBase":
    "Usa la base completa de la API, incluida la ruta de versión de la pasarela.",
  "providers.baseUrl.appends":
    "El SDK añade {{suffix}}. La ruta de la API es {{path}}.",
  "providers.baseUrl.suffix": "La ruta debe terminar en {{suffix}}.",
  "providers.baseUrl.invalid":
    "Introduce una URL HTTP(S) sin credenciales, consulta ni fragmento.",
  "providers.baseUrl.aria": "URL base de {{provider}}",
  "providers.key": "Clave de API configurada",
  "providers.testOutcome.unknown":
    "Se desconoce el resultado de la prueba de conexión.",
  "providers.save": "Guardar",
  "providers.saving": "Guardando…",
  "providers.test": "Probar",
  "providers.testing": "Probando…",
  "providers.connectionOk": "Conexión correcta",
  "providers.models.error": "No se pudieron cargar los modelos.",
  "providers.filter": "Buscar proveedores…",
  "providers.filter.clear": "Borrar la búsqueda de proveedores",
  "providers.filter.empty": "Ningún proveedor coincide con «{{query}}».",
  "providers.configured": "Proveedores configurados",
  "providers.available": "Proveedores que puedes añadir",
  "providers.empty": "Sin proveedores",
  "providers.empty.sub":
    "El Runtime no informa proveedores de LLM compatibles.",
  "providers.managed": "Gestionada",
  "providers.unlink": "Desvincular la clave gestionada",
  "providers.unlink.title": "¿Desvincular la clave gestionada?",
  "providers.unlink.body":
    "Se quitará la referencia de {{provider}}. La clave gestionada se conservará.",
  "providers.fromEnv": "Del entorno",
  "providers.utility.title": "Modelo auxiliar",
  "providers.utility.desc":
    "Modelo para resúmenes, títulos y extracción de hechos.",
  "providers.utility.main": "Usar el modelo predeterminado de Runtime",
  "providers.embedding.title": "Modelo de embeddings",
  "providers.embedding.desc":
    "Mejora la clasificación de la memoria del agente.",
  "providers.embedding.off": "Desactivado",
  "providers.embedding.none":
    "Añade un proveedor compatible con embeddings, como OpenAI.",
  "providers.testOutcome.notConfigured":
    "Completa primero la configuración del proveedor.",
  "providers.testOutcome.failed":
    "No se pudo contactar al proveedor, o rechazó la petición de prueba.",
  "providers.apiKey.label": "Clave de API",
  "providers.baseUrl.label": "URL base",
  "providers.baseUrl.labelRequired": "URL base · obligatoria",
  "providers.baseUrl.required":
    "Este proveedor necesita una URL base para guardarse.",
  "providers.saveAndTest": "Guardar y probar",
  "providers.saved": "Guardado",
  "providers.role.loadError":
    "No se pudo cargar este ajuste, así que su valor actual es desconocido.",
  "providers.role.stale":
    "Se muestra el último valor conocido: la actualización falló.",
  "providers.notConfigured": "Sin configurar",
  "providers.role.unlisted": "El modelo actual no figura en el catálogo.",
  "providers.setup.done":
    "Hay un proveedor listo. Cierra Ajustes para volver: tu borrador sigue ahí.",
  "providers.roles.heading": "Funciones de modelo",
  "rpcError.invalid_credentials":
    "El proveedor rechazó la clave de API — revísala en los ajustes del proveedor.",
  "rpcError.timeout":
    "La petición al proveedor del modelo agotó el tiempo — comprueba la conexión y reintenta.",
  title: "Proveedores de modelos",
  cancel: "Cancelar",
  reading: "Cargando…",
  refresh: "Actualizar",
  retry: "Reintentar",
  "command.uncertain":
    "El resultado del comando original no está confirmado. Concílialo antes de emitir otro comando o cambiar de catálogo.",
  "command.reconcile": "Conciliar el comando original",
  "command.confirmed": "Resultado original confirmado",
  "read.retained": "Se conserva la última lectura aceptada.",
  close: "Cerrar",
  "providers.embedding.noPreset":
    "Los proveedores configurados no ofrecen ningún modelo de embeddings predefinido.",
};
