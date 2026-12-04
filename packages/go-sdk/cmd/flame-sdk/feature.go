package main

import (
	"errors"
	"flag"

	"github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/frame/sdk/go/contractgen"
	"github.com/Tangerg/frame/sdk/go/value"
)

func runFeature(args []string) error {
	flags := flag.NewFlagSet("flame-sdk feature", flag.ContinueOnError)
	source := flags.String("feature", "", "published Flame capability descriptor, or - for stdin")
	out := flags.String("out", ".", "artifact directory; empty writes only requested projections")
	ts := flags.String("ts", "", "TypeScript projection directory")
	goOut := flags.String("go-out", "", "Go projection file")
	goPackage := flags.String("go-package", "", "Go projection package")
	goPrefix := flags.String("go-prefix", "", "Go exported prefix")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *source == "" {
		return errors.New("one feature descriptor is required")
	}
	config := contractgen.GenerateConfig{Source: *source, ArtifactDirectory: *out, TypeScriptDirectory: *ts, Decode: decodeFeature}
	if *goOut != "" {
		config.Go = []contractgen.GoOutput{{Path: *goOut, Package: *goPackage, Prefix: *goPrefix}}
	}
	return contractgen.Generate(config)
}

func decodeFeature(data []byte) (contractgen.Publication, error) {
	capability, err := contract.ParseCapability(data)
	if err != nil {
		return contractgen.Publication{}, err
	}
	descriptor := capability.Descriptor()
	encoded, err := value.EncodeJSON(descriptor)
	if err != nil {
		return contractgen.Publication{}, err
	}
	return contractgen.Publication{
		Service: capability.Service(), Descriptor: encoded, Identity: capability.Identity(),
		Metadata: map[string]string{"protocol": descriptor.Protocol, "reference": descriptor.Reference,
			"composition": string(descriptor.Composition), "scope": descriptor.Scope},
	}, nil
}
