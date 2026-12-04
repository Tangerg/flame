package protocol

// RequestMetaMember carries RequestMeta inside every request's params object.
const RequestMetaMember = "_meta"

type RequestMeta struct {
	ProtocolVersion    *string             `json:"protocolVersion,omitzero"`
	ClientInfo         *ClientInfo         `json:"clientInfo,omitzero"`
	ClientCapabilities *ClientCapabilities `json:"clientCapabilities,omitzero"`
}

func (m RequestMeta) Clone() RequestMeta {
	if m.ProtocolVersion != nil {
		m.ProtocolVersion = new(*m.ProtocolVersion)
	}
	if m.ClientInfo != nil {
		m.ClientInfo = new(*m.ClientInfo)
	}
	m.ClientCapabilities = m.ClientCapabilities.Clone()
	return m
}
