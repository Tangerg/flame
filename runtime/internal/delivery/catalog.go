package delivery

var contract = buildContract()

func buildContract() *Registry {
	registry := newRegistry()
	registerLifecycle(registry)
	registerCommands(registry)
	registerSessions(registry)
	registerProjects(registry)
	registerRuns(registry)
	registerRequests(registry)
	registerPlan(registry)
	registerItems(registry)
	registerInputs(registry)
	registerWorkspace(registry)
	registerRuntimeSubscription(registry)
	registerSkills(registry)
	registerAgentDocs(registry)
	registerMCP(registry)
	registerPlugins(registry)
	registerHooks(registry)
	registerApproval(registry)
	registerGoals(registry)
	registerProviders(registry)
	registerModels(registry)
	registerTools(registry)
	registerUsage(registry)
	registerFeedback(registry)
	registry.requireReplayOwners()
	return registry
}

func requires(features ...string) []CapabilityRule {
	return []CapabilityRule{{Requires: features}}
}
