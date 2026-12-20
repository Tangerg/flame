package main

import (
	"bytes"
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/tooling/internal/firstparty"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

const (
	runtimeExecutable     = "flame-runtime"
	cliExecutable         = "flame"
	configFile            = "config.yaml"
	originalSaveCommand   = "qualification-original-save"
	originalRemoveCommand = "qualification-original-remove"
)

const qualificationTimeout = 90 * time.Second

func main() {
	distribution := flag.String("distribution", "", "absolute built Runtime/CLI distribution")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), qualificationTimeout)
	defer cancel()
	if err := qualify(ctx, *distribution); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("managed Node distribution qualified on %s/%s: host callback, CLI, restart, receipts, removal and retirement\n", runtime.GOOS, runtime.GOARCH)
}

const readinessPollInterval = 20 * time.Millisecond

type distribution struct {
	launchDir string
	stateDir  string
	remote    runtimeclient.RemoteConfig
	env       []string
	process   *exec.Cmd
	exited    <-chan error
	client    *runtimeclient.Client
}

func qualify(ctx context.Context, directory string) (err error) {
	deployment, err := localruntime.DistributionAt(directory)
	if err != nil {
		return err
	}
	node, err := deployment.Node()
	if err != nil {
		return err
	}
	if err := node.Verify(ctx); err != nil {
		return err
	}
	state, err := os.MkdirTemp("", "flame-node-qualification-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeState(state)) }()
	dist, err := newDistribution(deployment.Directory(), state)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dist.stop(ctx)) }()
	if err := dist.start(ctx); err != nil {
		return err
	}
	return dist.checkReports(ctx)
}

func removeState(state string) error {
	err := filepath.WalkDir(state, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.Chmod(path, filesystem.PrivateDirectoryMode)
		}
		return nil
	})
	return errors.Join(err, os.RemoveAll(state))
}

func newDistribution(directory, state string) (*distribution, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		return nil, err
	}
	token, err := localruntime.OpenToken(filepath.Join(state, "runtime-token"))
	if err != nil {
		return nil, err
	}
	env := []string{"PATH=", localruntime.ProductRootVariable + "=" + filepath.Join(state, "home"), "FLAME_PROVIDER=anthropic", "FLAME_MODEL=claude-opus-5", "FLAME_APIKEY=qualification-key", "FLAME_SERVER_LISTEN=" + address, "FLAME_SERVER_LOCALTOKENPATH=" + token.Path()}
	if home, ok := os.LookupEnv("HOME"); ok {
		env = append(env, "HOME="+home)
	}
	if err := os.WriteFile(filepath.Join(state, configFile), []byte("{}\n"), filesystem.PrivateFileMode); err != nil {
		return nil, err
	}
	launchDir := filepath.Join(state, "bin")
	if err := os.Mkdir(launchDir, filesystem.PrivateDirectoryMode); err != nil {
		return nil, err
	}
	for _, executable := range []string{runtimeExecutable, cliExecutable} {
		if err := os.Symlink(filepath.Join(directory, executable), filepath.Join(launchDir, executable)); err != nil {
			return nil, err
		}
	}
	return &distribution{launchDir: launchDir, stateDir: state, remote: runtimeclient.RemoteConfig{Endpoint: "http://" + address, Token: token.Value()}, env: env}, nil
}

func (d *distribution) start(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, filepath.Join(d.launchDir, runtimeExecutable))
	cmd.Dir, cmd.Env, cmd.Stderr = d.stateDir, d.env, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	d.process, d.exited = cmd, exited
	go func() { exited <- cmd.Wait() }()
	client, err := runtimeclient.Connect(ctx, d.remote)
	if err != nil {
		return err
	}
	d.client = client
	for {
		_, err := client.Discover(ctx)
		if err == nil {
			return nil
		}
		if _, connecting := errors.AsType[*net.OpError](err); !connecting {
			return err
		}
		select {
		case err := <-exited:
			d.process = nil
			if err == nil {
				return errors.New("qualification: Runtime exited before readiness")
			}
			return fmt.Errorf("qualification: Runtime exited before readiness: %w", err)
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(readinessPollInterval):
		}
	}
}

func (d *distribution) stop(ctx context.Context) error {
	var err error
	if d.client != nil {
		err = d.client.Close()
		d.client = nil
	}
	if d.process == nil {
		return err
	}
	signalErr := d.process.Process.Signal(os.Interrupt)
	if errors.Is(signalErr, os.ErrProcessDone) {
		signalErr = nil
	}
	select {
	case waitErr := <-d.exited:
		d.process = nil
		return errors.Join(err, signalErr, waitErr)
	case <-ctx.Done():
		killErr := d.process.Process.Kill()
		if errors.Is(killErr, os.ErrProcessDone) {
			killErr = nil
		}
		waitErr := <-d.exited
		d.process = nil
		return errors.Join(err, signalErr, ctx.Err(), killErr, waitErr)
	}
}

func (d *distribution) waitBackend(ctx context.Context, id string) error {
	for {
		request := protocol.ListMCPServersRequest{Origin: protocol.MCPOriginInstallation}
		for {
			servers, err := d.client.ListMCPServers(ctx, request)
			if err != nil {
				return err
			}
			for _, server := range servers.Data {
				if server.Release == nil || server.Release.InstallationID != id {
					continue
				}
				switch server.State {
				case protocol.MCPServerReady:
					return nil
				case protocol.MCPServerFailed:
					return errors.New("qualification: managed backend activation failed")
				case protocol.MCPServerDisabled, protocol.MCPServerDisconnected, protocol.MCPServerConnecting, protocol.MCPServerAuthorizationRequired:
				}
			}
			if servers.NextCursor == "" {
				break
			}
			request.Cursor = servers.NextCursor
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(readinessPollInterval):
		}
	}
}

func (d *distribution) captureRequest(ctx context.Context) (protocol.CallPluginRequest, error) {
	var query protocol.ListPluginsRequest
	for {
		installed, err := d.client.ListPlugins(ctx, query)
		if err != nil {
			return protocol.CallPluginRequest{}, err
		}
		for _, usage := range installed.Data {
			if usage.Selected.Name != "flame.usagereports" {
				continue
			}
			release, err := d.client.GetPluginRelease(ctx, protocol.ReleaseID{InstallationID: usage.ID, Release: usage.Selected.Digest})
			if err != nil {
				return protocol.CallPluginRequest{}, err
			}
			if len(release.Components) != 1 {
				break
			}
			contract, err := plugincontract.ParseCapability([]byte(firstparty.UsageReportsCapabilityJSON))
			if err != nil {
				return protocol.CallPluginRequest{}, err
			}
			input, err := json.Marshal(firstparty.UsageReportsCaptureV1Input{Period: firstparty.UsageReportsCaptureV1InputPeriodDaily})
			if err != nil {
				return protocol.CallPluginRequest{}, err
			}
			for _, contribution := range release.Contributions {
				if contribution.ID != "usage-reports" || contribution.Source.ContractDigest != contract.Identity().Digest().String() {
					continue
				}
				return protocol.CallPluginRequest{InvocationTarget: protocol.InvocationTarget{Source: contribution.Source, Operation: firstparty.UsageReportsCaptureV1Method, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: usage.ID}}, Input: input}, nil
			}
		}
		if installed.NextCursor == "" {
			break
		}
		query.Cursor = installed.NextCursor
	}
	return protocol.CallPluginRequest{}, errors.New("qualification: complete managed usage package is absent")
}

func (d *distribution) captureWithCLI(ctx context.Context, request protocol.CallPluginRequest) error {
	input, err := json.Marshal(request)
	if err != nil {
		return err
	}
	cli := exec.CommandContext(ctx, filepath.Join(d.launchDir, cliExecutable), "--config", filepath.Join(d.stateDir, configFile), "--runtime-url", d.remote.Endpoint, "plugins", "call", "--request", string(input), "--command-id", "cli_0123456789abcdef0123456789abcdef")
	cli.Dir, cli.Env, cli.Stderr = d.stateDir, append(d.env, "FLAME_RUNTIME_TOKEN="+d.remote.Token), os.Stderr
	output, err := cli.Output()
	if err != nil {
		return fmt.Errorf("qualification: CLI call: %w", err)
	}
	var reply protocol.PluginOutput
	if err := json.Unmarshal(output, &reply); err != nil || len(reply.Output) == 0 {
		return errors.Join(errors.New("qualification: CLI did not capture the installed capability"), err)
	}
	return nil
}

func (d *distribution) checkReports(ctx context.Context) error {
	request, err := d.captureRequest(ctx)
	if err != nil {
		return err
	}
	if err := d.waitBackend(ctx, request.Source.InstallationID); err != nil {
		return err
	}
	original, err := d.client.CallPlugin(ctx, request, protocol.CommandOptions{IdempotencyKey: originalSaveCommand})
	if err != nil {
		return err
	}
	if err := d.captureWithCLI(ctx, request); err != nil {
		return err
	}
	var header firstparty.UsageReportsCaptureV1Output
	if err := json.Unmarshal([]byte(original.Output), &header); err != nil {
		return err
	}
	read, err := reportRequest(request, firstparty.UsageReportsGetV2Method, firstparty.UsageReportsGetV2Input{Id: header.Id})
	if err != nil {
		return err
	}
	saved, err := d.client.CallPlugin(ctx, read, protocol.CommandOptions{IdempotencyKey: ""})
	if err != nil {
		return err
	}
	if err := d.restart(ctx, request.Source.InstallationID); err != nil {
		return err
	}
	if err := errors.Join(
		d.verifyOriginal(ctx, read, "", saved.Output),
		d.verifyOriginal(ctx, request, originalSaveCommand, original.Output),
	); err != nil {
		return err
	}
	remove, err := reportRequest(request, firstparty.UsageReportsDeleteV2Method, firstparty.UsageReportsDeleteV2Input{Id: header.Id})
	if err != nil {
		return err
	}
	removed, err := d.client.CallPlugin(ctx, remove, protocol.CommandOptions{IdempotencyKey: originalRemoveCommand})
	if err != nil {
		return err
	}
	var receipt firstparty.UsageReportsDeleteV2Output
	if err := json.Unmarshal([]byte(removed.Output), &receipt); err != nil {
		return err
	}
	if receipt.Id != header.Id {
		return errors.New("usage receipt names a different removed report")
	}
	if err := errors.Join(
		d.verifyOriginal(ctx, remove, originalRemoveCommand, removed.Output),
		d.verifyOriginal(ctx, request, originalSaveCommand, original.Output),
	); err != nil {
		return err
	}
	current, err := d.client.ListPlugins(ctx, protocol.ListPluginsRequest{InstallationID: request.Source.InstallationID})
	if err != nil {
		return err
	}
	if len(current.Data) != 1 {
		return errors.New("qualification: usage installation disappeared")
	}
	_, err = d.client.SetPluginEnablement(ctx, protocol.SetPluginEnablementRequest{ReleaseID: protocol.ReleaseID{InstallationID: request.Source.InstallationID, Release: request.Source.Release}, Version: current.Data[0].Version, Enabled: false}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	return err
}

func reportRequest(base protocol.CallPluginRequest, method string, input any) (protocol.CallPluginRequest, error) {
	encoded, err := json.Marshal(input)
	if err != nil {
		return protocol.CallPluginRequest{}, err
	}
	base.Operation, base.Input = method, encoded
	return base, nil
}

func (d *distribution) restart(ctx context.Context, installation string) error {
	if err := d.stop(ctx); err != nil {
		return err
	}
	if err := d.start(ctx); err != nil {
		return err
	}
	return d.waitBackend(ctx, installation)
}

func (d *distribution) verifyOriginal(ctx context.Context, request protocol.CallPluginRequest, key string, output []byte) error {
	reply, err := d.client.CallPlugin(ctx, request, protocol.CommandOptions{IdempotencyKey: key})
	if err != nil {
		return err
	}
	if !bytes.Equal(reply.Output, output) {
		return fmt.Errorf("qualification: %s result changed across restart", request.Operation)
	}
	return nil
}
