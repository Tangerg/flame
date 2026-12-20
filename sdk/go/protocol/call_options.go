package protocol

type CallOptions struct {
	RequestMeta RequestMeta
}

type CommandOptions struct {
	RequestMeta          RequestMeta
	IdempotencyKey       string
	IdempotencyNamespace string
}

type PluginCallOptions struct {
	RequestMeta          RequestMeta
	IdempotencyKey       string
	IdempotencyNamespace string
}

func (o PluginCallOptions) Clone() PluginCallOptions {
	o.RequestMeta = o.RequestMeta.Clone()
	return o
}

type SubscriptionOptions struct {
	RequestMeta RequestMeta
}

type CallMetadata struct {
	RequestMeta          RequestMeta
	IdempotencyKey       string
	IdempotencyNamespace string
}

func (o CallOptions) Metadata() CallMetadata {
	return CallMetadata{RequestMeta: o.RequestMeta}
}

func (o CommandOptions) Metadata() CallMetadata {
	return CallMetadata{RequestMeta: o.RequestMeta, IdempotencyKey: o.IdempotencyKey, IdempotencyNamespace: o.IdempotencyNamespace}
}

func (o PluginCallOptions) Metadata() CallMetadata {
	return CallMetadata{RequestMeta: o.RequestMeta, IdempotencyKey: o.IdempotencyKey, IdempotencyNamespace: o.IdempotencyNamespace}
}

func (o SubscriptionOptions) Metadata() CallMetadata {
	return CallMetadata{RequestMeta: o.RequestMeta}
}
