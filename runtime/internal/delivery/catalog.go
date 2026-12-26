package delivery

var contract = buildContract()

func buildContract() *Registry {
	registry := newRegistry()
	registerLifecycle(registry)
	registerCommands(registry)
	registerSessions(registry)
	registerProjects(registry)
	registerRuns(registry)
	registerModelCalls(registry)
	registerRequests(registry)
	registerPlan(registry)
	registerItems(registry)
	registerInputs(registry)
	registerWorkspace(registry)
	registerRuntimeSubscription(registry)
	registerSkills(registry)
	registerGuidance(registry)
	registerMCP(registry)
	registerPlugins(registry)
	registerBackends(registry)
	registerHooks(registry)
	registerApproval(registry)
	registerGoals(registry)
	registerProviders(registry)
	registerModels(registry)
	registerTools(registry)
	registerUsage(registry)
	registerFeedback(registry)
	return registry
}

func requires(features ...string) []CapabilityRule {
	return []CapabilityRule{{Requires: features}}
}
