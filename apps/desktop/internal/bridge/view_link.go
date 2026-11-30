package bridge

type ViewLink struct {
	URL string `json:"url,omitempty"`
}

//flame:event ViewLink
const ViewLinkAvailableEvent = "desktop:view-link-available"
