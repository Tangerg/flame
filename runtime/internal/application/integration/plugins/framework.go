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

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const (
	hostUnitPrefix      = "host/"
	componentUnitPrefix = "component/"
)

// Values may contain credentials and must not be forwarded to a browser realm.
type FrameworkConfiguration struct {
	Source          plugin.PackageSource   `json:"source"`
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

func BackendUnit(server mcpserver.ServerName) frame.UnitID {
	return backend.UnitID(server.String())
}

func BackendServer(unit frame.UnitID) (mcpserver.ServerName, error) {
	value, found := backend.UnitName(unit)
	if !found {
		return mcpserver.ServerName{}, plugin.ErrInvalid
	}
	return mcpserver.ParseServerName(value)
}

// HostUnit serves Runtime's services to exactly one backend of its release.
func HostUnit(server mcpserver.ServerName) frame.UnitID {
	return frame.UnitID(hostUnitPrefix + server.String())
}

func HostServer(unit frame.UnitID) (mcpserver.ServerName, error) {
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
	values        []frame.Contract[any]
	host, backend []frame.ExportDeclaration
}

func (c *backendContracts) declare(services map[string]frame.Capability) ([]frame.ExportDeclaration, error) {
	exports := make([]frame.ExportDeclaration, 0, len(services))
	for _, name := range slices.Sorted(maps.Keys(services)) {
		contract, err := frame.NewPortableContract[any]("1", services[name])
		if err != nil {
			return nil, err
		}
		c.values = append(c.values, contract)
		exports = append(exports, frame.ExportDeclaration{Name: name, Contract: contract.Ref()})
	}
	return exports, nil
}

var fixedBackendContracts = sync.OnceValues(func() (backendContracts, error) {
	imports, importsErr := backend.FixedImports()
	exports, exportsErr := backend.FixedExports()
	if err := errors.Join(importsErr, exportsErr); err != nil {
		return backendContracts{}, err
	}
	var contracts backendContracts
	var err error
	contracts.host, err = contracts.declare(imports)
	if err != nil {
		return backendContracts{}, err
	}
	contracts.backend, err = contracts.declare(exports)
	return contracts, err
})

// HostExports names the contracts a host unit serves.
func HostExports() ([]frame.ExportDeclaration, error) {
	contracts, err := fixedBackendContracts()
	return slices.Clone(contracts.host), err
}

// BackendExport names one export of a backend unit by its contract.
func BackendExport(source frame.UnitRef, name string) (frame.ExportRef, error) {
	contracts, err := fixedBackendContracts()
	if err != nil {
		return frame.ExportRef{}, err
	}
	for _, export := range contracts.backend {
		if export.Name == name {
			return source.Export(name, export.Contract), nil
		}
	}
	return frame.ExportRef{}, plugin.ErrInvalid
}

const PointValuesUnit frame.UnitID = "point-values"

func ComponentUnit(id plugin.ContributionID) frame.UnitID {
	return frame.UnitID(componentUnitPrefix + id.String())
}

func ComponentContract() (frame.Contract[any], error) {
	return frame.NewContract[any]("io.github.tangerg.flame/component", "1")
}

func capabilityDeclarations(encoded framevalue.JSON) (frame.Point[framevalue.JSON, any], frame.Contract[any], error) {
	var point frame.Point[framevalue.JSON, any]
	contract, err := plugincontract.ParseCapability(encoded.Bytes())
	if err != nil {
		return point, frame.Contract[any]{}, err
	}
	// Frame registers one immutable declaration per name and version. Two
	// installations may expose the same role with different accepted contracts.
	version := contract.Identity().Digest().String()
	value, err := frame.NewPortableContract[any](version, contract.Service())
	if err != nil {
		return point, value, err
	}
	point, err = frame.NewPortablePoint[framevalue.JSON](contract.Config().Reference, version, []byte(`{"type":"null"}`), value)
	return point, value, err
}

func dataPointDeclarations(contract *plugincontract.Point) (frame.Point[framevalue.JSON, framevalue.JSON], frame.Contract[framevalue.JSON], error) {
	var point frame.Point[framevalue.JSON, framevalue.JSON]
	if contract == nil {
		return point, frame.Contract[framevalue.JSON]{}, plugin.ErrInvalid
	}
	definition := contract.Definition()
	version := contract.Identity().Digest().String()
	value, err := frame.NewDescriptorContract[framevalue.JSON](definition.Reference, version, contract.Identity().Bytes())
	if err != nil {
		return point, value, err
	}
	point, err = frame.NewPortablePoint[framevalue.JSON](definition.Reference, version, definition.Value, value)
	return point, value, err
}

type FrameworkDefinition struct {
	Units     []frame.Unit
	Contracts []frame.Declaration
}

func ProjectFrameworkDeclaration(declaration plugin.Declaration, host frame.SetupFunc) (FrameworkDefinition, error) {
	projection := frameworkProjection{contracts: map[frame.ContractRef]frame.Declaration{}}
	units := make([]frame.Unit, 0, 2*len(declaration.Servers)+1)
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
	contracts map[frame.ContractRef]frame.Declaration
}

func (p frameworkProjection) capability(encoded framevalue.JSON) (frame.ContractRef, error) {
	point, value, err := capabilityDeclarations(encoded)
	if err != nil {
		return frame.ContractRef{}, err
	}
	p.contracts[value.Ref()] = value
	p.contracts[point.Ref()] = point
	return point.Ref(), nil
}

func (p frameworkProjection) dataPoint(encoded framevalue.JSON) (frame.Point[framevalue.JSON, framevalue.JSON], error) {
	contract, err := plugincontract.ParsePoint(encoded.Bytes())
	if err != nil {
		return frame.Point[framevalue.JSON, framevalue.JSON]{}, err
	}
	point, value, err := dataPointDeclarations(contract)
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
	for _, contract := range contracts.values {
		p.contracts[contract.Ref()] = contract
	}
	return contracts, nil
}

// Isolated backends declare the same imports without a provider.
func (p frameworkProjection) backendUnit(declaration plugin.Declaration, server mcpserver.ServerName) (frame.Unit, error) {
	contracts, err := p.fixedContracts()
	if err != nil {
		return frame.Unit{}, err
	}
	unit := frame.UnitDeclaration{ID: BackendUnit(server), Profile: frame.LocalProcess,
		Exports: slices.Clone(contracts.backend),
	}
	for _, export := range contracts.host {
		unit.Imports = append(unit.Imports, frame.ImportDeclaration{Slot: export.Name, Contract: export.Contract, Optional: true})
	}
	for _, contribution := range declaration.Contributions {
		if contribution.Server != server {
			continue
		}
		ref, err := p.capability(contribution.Contract)
		if err != nil {
			return frame.Unit{}, err
		}
		unit.Exports = append(unit.Exports, frame.ExportDeclaration{Name: contribution.ID.String(), Contract: ref})
		for _, requirement := range contribution.Requires {
			ref, err := p.capability(requirement.Contract)
			if err != nil {
				return frame.Unit{}, err
			}
			unit.Imports = append(unit.Imports, frame.ImportDeclaration{Slot: requirementSlot(contribution.ID, requirement.ID), Contract: ref, Optional: requirement.Optional})
		}
	}
	return frame.Unit{Declaration: unit}, nil
}

func (p frameworkProjection) hostUnit(server mcpserver.ServerName, setup frame.SetupFunc) (frame.Unit, error) {
	contracts, err := p.fixedContracts()
	if err != nil {
		return frame.Unit{}, err
	}
	return frame.Unit{Setup: setup, Declaration: frame.UnitDeclaration{ID: HostUnit(server), Profile: frame.NativeGo,
		Imports: []frame.ImportDeclaration{}, Exports: slices.Clone(contracts.host)}}, nil
}

func (p frameworkProjection) pointValuesUnit(contributions []plugin.PointValue) (frame.Unit, error) {
	unit := frame.UnitDeclaration{ID: PointValuesUnit, Profile: frame.NativeGo, Imports: []frame.ImportDeclaration{}, Exports: []frame.ExportDeclaration{}}
	values := make([]frame.ExportValue, 0, len(contributions))
	for _, contribution := range contributions {
		point, err := p.dataPoint(contribution.Contract)
		if err != nil {
			return frame.Unit{}, err
		}
		offer := frame.Offer(contribution.ID.String(), point)
		unit.Exports = append(unit.Exports, offer.Declaration())
		values = append(values, offer.Value(contribution.Value, contribution.Value))
	}
	return frame.Unit{Declaration: unit, Setup: func(context.Context, frame.Setup) ([]frame.ExportValue, error) {
		return slices.Clone(values), nil
	}}, nil
}

func (p frameworkProjection) componentUnits(components []plugin.ClientComponent) ([]frame.Unit, error) {
	contract, err := ComponentContract()
	if err != nil {
		return nil, err
	}
	p.contracts[contract.Ref()] = contract
	units := make([]frame.Unit, 0, len(components))
	for _, component := range components {
		units = append(units, frame.Unit{Declaration: frame.UnitDeclaration{ID: ComponentUnit(component.ID), Profile: frame.BrowserJS, Imports: []frame.ImportDeclaration{}, Exports: []frame.ExportDeclaration{{Name: extension.ComponentExport, Contract: contract.Ref()}}}})
	}
	return units, nil
}

func (p frameworkProjection) sortedContracts() []frame.Declaration {
	contracts := slices.Collect(maps.Values(p.contracts))
	slices.SortFunc(contracts, func(a, b frame.Declaration) int {
		return strings.Compare(string(a.Ref().Kind)+a.Ref().String(), string(b.Ref().Kind)+b.Ref().String())
	})
	return contracts
}

func (b ContributionBinding) exportRef() (frame.ExportRef, error) {
	unit := frame.UnitRef{InstallationID: b.InstallationID().Host(), Release: b.Digest, UnitID: BackendUnit(b.server.Name())}
	return contributionExport(unit, b.ContributionID, b.Contract)
}

func contributionExport(unit frame.UnitRef, id plugin.ContributionID, encoded framevalue.JSON) (frame.ExportRef, error) {
	point, _, err := capabilityDeclarations(encoded)
	if err != nil {
		return frame.ExportRef{}, err
	}
	return unit.Export(id.String(), point.Ref()), nil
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
