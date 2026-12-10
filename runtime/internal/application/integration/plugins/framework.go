package plugins

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
	framehost "github.com/Tangerg/frame/sdk/go/host"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const (
	hostUnitPrefix      = "host/"
	componentUnitPrefix = "component/"
)

// Values may contain credentials and must not be forwarded to a browser realm.
type FrameworkConfiguration struct {
	Source          string                 `json:"source"`
	Values          map[string]string      `json:"values"`
	DisabledServers []mcpserver.ServerName `json:"disabledServers"`
	DisabledSkills  []string               `json:"disabledSkills"`
}

func EncodeFrameworkConfiguration(record plugin.Record) ([]byte, error) {
	value := FrameworkConfiguration{Source: record.Source, Values: record.Values, DisabledServers: slices.Clone(record.DisabledServers), DisabledSkills: slices.Clone(record.DisabledSkills)}
	if value.Values == nil {
		value.Values = map[string]string{}
	}
	if value.DisabledServers == nil {
		value.DisabledServers = []mcpserver.ServerName{}
	}
	if value.DisabledSkills == nil {
		value.DisabledSkills = []string{}
	}
	slices.SortFunc(value.DisabledServers, func(a, b mcpserver.ServerName) int { return strings.Compare(a.String(), b.String()) })
	slices.Sort(value.DisabledSkills)
	encoded, err := framevalue.EncodeJSON(value)
	if err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

func DecodeFrameworkConfiguration(record framehost.InstallationRecord) (plugin.Record, error) {
	var value FrameworkConfiguration
	if err := json.Unmarshal(record.Configuration, &value, json.RejectUnknownMembers(true)); err != nil {
		return plugin.Record{}, err
	}
	id, err := identity.ParseHostInstallation(record.ID)
	if err != nil {
		return plugin.Record{}, err
	}
	digest := record.Release
	if err := digest.Validate(); err != nil {
		return plugin.Record{}, err
	}
	return plugin.Record{ID: id, Source: value.Source, Selected: digest, Enabled: record.Enabled, Values: value.Values, DisabledServers: value.DisabledServers, DisabledSkills: value.DisabledSkills}, nil
}

func BackendUnit(server mcpserver.ServerName) framehost.UnitID {
	return backend.UnitID(server.String())
}

func BackendServer(unit framehost.UnitID) (mcpserver.ServerName, error) {
	value, found := backend.UnitName(unit)
	if !found {
		return mcpserver.ServerName{}, plugin.ErrInvalid
	}
	return mcpserver.ParseServerName(value)
}

// HostUnit serves Runtime's services to exactly one backend of its release.
func HostUnit(server mcpserver.ServerName) framehost.UnitID {
	return framehost.UnitID(hostUnitPrefix + server.String())
}

func HostServer(unit framehost.UnitID) (mcpserver.ServerName, error) {
	value, found := strings.CutPrefix(string(unit), hostUnitPrefix)
	if !found {
		return mcpserver.ServerName{}, plugin.ErrInvalid
	}
	return mcpserver.ParseServerName(value)
}

func requirementSlot(contribution, requirement plugin.ContributionID) string {
	return backend.RequirementSlot(contribution.String(), requirement.String())
}

type backendContracts struct {
	runtime, host, receipts, tools framehost.Contract[any]
}

var fixedBackendContracts = sync.OnceValues(func() (backendContracts, error) {
	imports, importsErr := backend.FixedImports()
	exports, exportsErr := backend.FixedExports()
	if err := errors.Join(importsErr, exportsErr); err != nil {
		return backendContracts{}, err
	}
	var contracts backendContracts
	var err error
	for _, entry := range []struct {
		target     *framehost.Contract[any]
		capability *frame.Capability
	}{{&contracts.runtime, imports[backend.RuntimeImport]}, {&contracts.host, imports[backend.HostImport]}, {&contracts.receipts, exports[backend.ReceiptsExport]}, {&contracts.tools, exports[backend.ToolsExport]}} {
		if *entry.target, err = framehost.NewPortableContract[any]("1", entry.capability); err != nil {
			return backendContracts{}, err
		}
	}
	return contracts, nil
})

// HostExports names the contracts a host unit serves.
func HostExports() (runtime, host framehost.ExportDeclaration, err error) {
	contracts, err := fixedBackendContracts()
	if err != nil {
		return runtime, host, err
	}
	return framehost.ExportDeclaration{Name: backend.RuntimeImport, Contract: contracts.runtime.Ref()},
		framehost.ExportDeclaration{Name: backend.HostImport, Contract: contracts.host.Ref()}, nil
}

// BackendExport names one export of a backend unit by its contract.
func BackendExport(source framehost.UnitRef, name string) (framehost.ExportRef, error) {
	contracts, err := fixedBackendContracts()
	if err != nil {
		return framehost.ExportRef{}, err
	}
	switch name {
	case backend.ReceiptsExport:
		return source.Export(name, contracts.receipts.Ref()), nil
	case backend.ToolsExport:
		return source.Export(name, contracts.tools.Ref()), nil
	default:
		return framehost.ExportRef{}, plugin.ErrInvalid
	}
}

const PointValuesUnit framehost.UnitID = "point-values"

func ComponentUnit(id plugin.ContributionID) framehost.UnitID {
	return framehost.UnitID(componentUnitPrefix + id.String())
}

func ComponentContract() (framehost.Contract[any], error) {
	return framehost.NewContract[any]("io.github.tangerg.flame/component", "1")
}

func capabilityContract(contract *plugincontract.Capability) (framehost.Contract[any], error) {
	if contract == nil {
		return framehost.Contract[any]{}, plugin.ErrInvalid
	}
	return framehost.NewPortableContract[any]("1", contract.Service())
}

func capabilityPoint(contract *plugincontract.Capability) (framehost.Point[framevalue.JSON, any], error) {
	value, err := capabilityContract(contract)
	if err != nil {
		return framehost.Point[framevalue.JSON, any]{}, err
	}
	return framehost.NewPortablePoint[framevalue.JSON](contract.Config().Reference, "1", []byte(`{"type":"null"}`), value)
}

func portableDataPoint(contract *plugincontract.Point) (framehost.Point[framevalue.JSON, framevalue.JSON], error) {
	if contract == nil {
		return framehost.Point[framevalue.JSON, framevalue.JSON]{}, plugin.ErrInvalid
	}
	value, err := framehost.NewDescriptorContract[framevalue.JSON](contract.Definition().Reference, "1", contract.Identity().Bytes())
	if err != nil {
		return framehost.Point[framevalue.JSON, framevalue.JSON]{}, err
	}
	return framehost.NewPortablePoint[framevalue.JSON](contract.Definition().Reference, "1", contract.Definition().Value, value)
}

type FrameworkDefinition struct {
	Units     []framehost.Unit
	Contracts []framehost.Declaration
}

func ProjectFrameworkDeclaration(declaration plugin.Declaration, host framehost.SetupFunc) (FrameworkDefinition, error) {
	projection := frameworkProjection{contracts: map[framehost.ContractRef]framehost.Declaration{}}
	units := make([]framehost.Unit, 0, 2*len(declaration.Servers)+1)
	for _, server := range declaration.Servers {
		backendUnit, err := projection.backendUnit(declaration, server.Name)
		if err != nil {
			return FrameworkDefinition{}, err
		}
		hostUnit, err := projection.hostUnit(server.Name, host)
		if err != nil {
			return FrameworkDefinition{}, err
		}
		units = append(units, backendUnit, hostUnit)
	}
	for _, definition := range declaration.Points {
		if _, err := projection.dataPoint(definition.Contract); err != nil {
			return FrameworkDefinition{}, err
		}
	}
	if len(declaration.PointValues) > 0 {
		unit, err := projection.pointValuesUnit(declaration.PointValues)
		if err != nil {
			return FrameworkDefinition{}, err
		}
		units = append(units, unit)
	}
	if len(declaration.Components) > 0 {
		components, err := projection.componentUnits(declaration.Components)
		if err != nil {
			return FrameworkDefinition{}, err
		}
		units = append(units, components...)
	}
	return FrameworkDefinition{Units: units, Contracts: projection.sortedContracts()}, nil
}

type frameworkProjection struct {
	contracts map[framehost.ContractRef]framehost.Declaration
}

func (p frameworkProjection) capability(encoded framevalue.JSON) (framehost.ContractRef, error) {
	contract, err := plugincontract.ParseCapability(encoded.Bytes())
	if err != nil {
		return framehost.ContractRef{}, err
	}
	value, err := capabilityContract(contract)
	if err != nil {
		return framehost.ContractRef{}, err
	}
	point, err := capabilityPoint(contract)
	if err != nil {
		return framehost.ContractRef{}, err
	}
	p.contracts[value.Ref()] = value
	p.contracts[point.Ref()] = point
	return point.Ref(), nil
}

func (p frameworkProjection) dataPoint(encoded framevalue.JSON) (framehost.Point[framevalue.JSON, framevalue.JSON], error) {
	point, value, err := dataPointDeclarations(encoded)
	if err != nil {
		return point, err
	}
	p.contracts[value.Ref()] = value
	p.contracts[point.Ref()] = point
	return point, nil
}

func (p frameworkProjection) fixedContracts() (backendContracts, error) {
	contracts, err := fixedBackendContracts()
	if err != nil {
		return contracts, err
	}
	for _, contract := range []framehost.Contract[any]{contracts.runtime, contracts.host, contracts.receipts, contracts.tools} {
		p.contracts[contract.Ref()] = contract
	}
	return contracts, nil
}

// Both host imports are optional: an isolated release plans them without a provider.
func (p frameworkProjection) backendUnit(declaration plugin.Declaration, server mcpserver.ServerName) (framehost.Unit, error) {
	contracts, err := p.fixedContracts()
	if err != nil {
		return framehost.Unit{}, err
	}
	unit := framehost.UnitDeclaration{ID: BackendUnit(server), Profile: framehost.LocalProcess,
		Imports: []framehost.ImportDeclaration{
			{Slot: backend.RuntimeImport, Contract: contracts.runtime.Ref(), Optional: true},
			{Slot: backend.HostImport, Contract: contracts.host.Ref(), Optional: true},
		},
		Exports: []framehost.ExportDeclaration{
			{Name: backend.ReceiptsExport, Contract: contracts.receipts.Ref()},
			{Name: backend.ToolsExport, Contract: contracts.tools.Ref()},
		},
	}
	for _, contribution := range declaration.Contributions {
		if contribution.Server != server {
			continue
		}
		ref, err := p.capability(contribution.Contract)
		if err != nil {
			return framehost.Unit{}, err
		}
		unit.Exports = append(unit.Exports, framehost.ExportDeclaration{Name: contribution.ID.String(), Contract: ref})
		for _, requirement := range contribution.Requires {
			ref, err := p.capability(requirement.Contract)
			if err != nil {
				return framehost.Unit{}, err
			}
			unit.Imports = append(unit.Imports, framehost.ImportDeclaration{Slot: requirementSlot(contribution.ID, requirement.ID), Contract: ref, Optional: requirement.Optional})
		}
	}
	return framehost.Unit{Declaration: unit}, nil
}

func (p frameworkProjection) hostUnit(server mcpserver.ServerName, setup framehost.SetupFunc) (framehost.Unit, error) {
	if _, err := p.fixedContracts(); err != nil {
		return framehost.Unit{}, err
	}
	runtime, host, err := HostExports()
	if err != nil {
		return framehost.Unit{}, err
	}
	return framehost.Unit{Setup: setup, Declaration: framehost.UnitDeclaration{ID: HostUnit(server), Profile: framehost.NativeGo,
		Imports: []framehost.ImportDeclaration{}, Exports: []framehost.ExportDeclaration{runtime, host}}}, nil
}

func (p frameworkProjection) pointValuesUnit(contributions []plugin.PointValue) (framehost.Unit, error) {
	unit := framehost.UnitDeclaration{ID: PointValuesUnit, Profile: framehost.NativeGo, Imports: []framehost.ImportDeclaration{}, Exports: []framehost.ExportDeclaration{}}
	values := make([]framehost.ExportValue, 0, len(contributions))
	for _, contribution := range contributions {
		point, err := p.dataPoint(contribution.Contract)
		if err != nil {
			return framehost.Unit{}, err
		}
		offer := framehost.Offer(contribution.ID.String(), point)
		unit.Exports = append(unit.Exports, framehost.Exports(offer)...)
		values = append(values, offer.Value(contribution.Value, contribution.Value))
	}
	return framehost.Unit{Declaration: unit, Setup: func(context.Context, framehost.Setup) ([]framehost.ExportValue, error) {
		return slices.Clone(values), nil
	}}, nil
}

func (p frameworkProjection) componentUnits(components []plugin.ClientComponent) ([]framehost.Unit, error) {
	contract, err := ComponentContract()
	if err != nil {
		return nil, err
	}
	p.contracts[contract.Ref()] = contract
	units := make([]framehost.Unit, 0, len(components))
	for _, component := range components {
		units = append(units, framehost.Unit{Declaration: framehost.UnitDeclaration{ID: ComponentUnit(component.ID), Profile: framehost.BrowserJS, Imports: []framehost.ImportDeclaration{}, Exports: []framehost.ExportDeclaration{{Name: extension.ComponentExport, Contract: contract.Ref()}}}})
	}
	return units, nil
}

func (p frameworkProjection) sortedContracts() []framehost.Declaration {
	contracts := slices.Collect(maps.Values(p.contracts))
	slices.SortFunc(contracts, func(a, b framehost.Declaration) int {
		return strings.Compare(string(a.Ref().Kind)+a.Ref().String(), string(b.Ref().Kind)+b.Ref().String())
	})
	return contracts
}

func dataPointDeclarations(encoded framevalue.JSON) (framehost.Point[framevalue.JSON, framevalue.JSON], framehost.Contract[framevalue.JSON], error) {
	var point framehost.Point[framevalue.JSON, framevalue.JSON]
	var value framehost.Contract[framevalue.JSON]
	contract, err := plugincontract.ParsePoint(encoded.Bytes())
	if err != nil {
		return point, value, err
	}
	point, err = portableDataPoint(contract)
	if err != nil {
		return point, value, err
	}
	value, err = framehost.BindContract[framevalue.JSON](point.ValueContract(), contract.Identity().Bytes())
	return point, value, err
}

func ContributionSource(binding ContributionBinding) (framehost.ExportRef, error) {
	contract, err := plugincontract.ParseCapability(binding.Contract.Bytes())
	if err != nil {
		return framehost.ExportRef{}, err
	}
	point, err := capabilityPoint(contract)
	if err != nil {
		return framehost.ExportRef{}, err
	}
	return framehost.ExportRef{InstallationID: binding.InstallationID.Host(), Release: binding.Digest, UnitID: BackendUnit(binding.ServerName), Export: binding.ContributionID.String(), Contract: point.Ref()}, nil
}

func FrameworkError(err error) error {
	switch {
	case errors.Is(err, framehost.ErrDependencyCycle), errors.Is(err, frame.ErrInvalid), errors.Is(err, frame.ErrContractMismatch):
		return errors.Join(plugin.ErrInvalid, err)
	case errors.Is(err, framehost.ErrStaleBinding):
		return errors.Join(plugin.ErrStale, err)
	case errors.Is(err, framehost.ErrInUse):
		return errors.Join(plugin.ErrInUse, err)
	case errors.Is(err, framehost.ErrUnavailable), errors.Is(err, framehost.ErrAmbiguous), errors.Is(err, framehost.ErrFenced):
		return errors.Join(plugin.ErrUnavailable, err)
	default:
		return err
	}
}
