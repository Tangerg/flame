package contract

//go:generate sh -c "go run github.com/Tangerg/flame/plugins/web/backend/cmd/contracts | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	"github.com/Tangerg/flame/plugins/web/contracts"
	"github.com/Tangerg/flame/plugins/web/internal/capture"
	"github.com/Tangerg/flame/plugins/web/internal/wire"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/scope/tools/httpreq"
	"github.com/Tangerg/scope/tools/web"
)

type Contracts struct {
	Capability *plugincontract.Capability
	Search     frame.TypedMethod[web.SearchRequest, wire.SearchResponse]
	Fetch      frame.TypedMethod[web.FetchRequest, capture.Page]
	Browse     frame.TypedMethod[wire.BrowseInput, capture.Page]
	Request    frame.TypedMethod[httpreq.Request, httpreq.Response]
}

func NewContracts() (Contracts, error) {
	capability, err := plugincontract.ParseCapability([]byte(contracts.CapabilityJSON))
	if err != nil {
		return Contracts{}, err
	}
	methods := plugincontract.NewMethodSet(capability)
	c := Contracts{
		Capability: capability,
		Search:     plugincontract.Bind[web.SearchRequest, wire.SearchResponse](methods, contracts.SearchV1Method),
		Fetch:      plugincontract.Bind[web.FetchRequest, capture.Page](methods, contracts.FetchV1Method),
		Browse:     plugincontract.Bind[wire.BrowseInput, capture.Page](methods, contracts.BrowseV1Method),
		Request:    plugincontract.Bind[httpreq.Request, httpreq.Response](methods, contracts.RequestV1Method),
	}
	if err := methods.Err(); err != nil {
		return Contracts{}, err
	}
	return c, nil
}
