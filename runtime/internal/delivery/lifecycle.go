package delivery

const RuntimeDescribe Name = "runtime.describe"

func registerLifecycle(registry *Registry) {
	registry.query(MethodMeta{Name: RuntimeDescribe, GoName: "Discover"},
		registry.discover)
}
