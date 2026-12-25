package protocol

//flame:enum
type ItemOrder string

const (
	ItemOrderAsc  ItemOrder = "asc"
	ItemOrderDesc ItemOrder = "desc"
)

type ItemReadWindow struct {
	ItemBytes *int `json:"itemBytes,omitzero"`
}

//flame:enum
type MessagePhase string

const (
	MessagePhaseCommentary  MessagePhase = "commentary"
	MessagePhaseFinalAnswer MessagePhase = "final"
)

type GetItemRequest struct {
	SessionKey
	ItemID string `json:"itemId"`
}
