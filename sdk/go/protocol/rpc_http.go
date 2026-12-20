package protocol

const (
	InfoPath             = "/info"
	RPCCallStatus        = 200
	RPCDocumentMediaType = "application/json"
	RPCStreamMediaType   = "text/event-stream"
	HTTPProblemMediaType = "application/problem+json"
	HTTPProblemNamespace = "urn:flame:transport:"
)

type RuntimeInfo struct {
	Product  string `json:"product"`
	Revision string `json:"revision"`
	Build    string `json:"build"`
}

type HTTPProblem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail"`
}
