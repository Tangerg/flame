package mcp

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/frame/sdk/go"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

type activationProbe struct {
	startError error
	starts     atomic.Int32
	releases   atomic.Int32
}

func (p *activationProbe) Start() error {
	p.starts.Add(1)
	return p.startError
}

func (p *activationProbe) Close() error {
	p.releases.Add(1)
	return nil
}

func TestConfiguredBackendAdmitsBusinessCallsOnlyAfterActivation(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		startError error
	}{
		{name: "successful start"},
		{name: "failed start", startError: errors.New("activation fixture refused startup")},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ctx := t.Context()
			server := sdk.NewServer(&sdk.Implementation{Name: "activation-fixture", Version: "1"}, nil)
			backend, err := NewBackend(server)
			if err != nil {
				t.Fatal(err)
			}
			resource := &activationProbe{startError: scenario.startError}
			if err := backend.OnSetup(func(context.Context, Setup) (io.Closer, error) {
				return resource, nil
			}); err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			command := testMethod[struct{}, bool](t, "fixture.activation-command", frame.Command)
			if err := command.RegisterServer(backend, nil, func(context.Context, *sdk.ServerSession, Command[struct{}]) (bool, error) {
				calls.Add(1)
				return true, nil
			}); err != nil {
				t.Fatal(err)
			}
			const toolName = "activation-probe"
			sdk.AddTool(server, &sdk.Tool{Name: toolName}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, struct{}, error) {
				calls.Add(1)
				return &sdk.CallToolResult{}, struct{}{}, nil
			})
			if err := backend.Publish(); err != nil {
				t.Fatal(err)
			}
			client := sdk.NewClient(&sdk.Implementation{Name: "activation-client", Version: "1"}, nil)
			if err := RegisterClient(client); err != nil {
				t.Fatal(err)
			}
			serverTransport, clientTransport := sdk.NewInMemoryTransports()
			serverSession, err := server.Connect(ctx, serverTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			session, err := client.Connect(ctx, clientTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := errors.Join(session.Close(), serverSession.Close(), backend.Close()); err != nil {
					t.Error(err)
				}
				if got := resource.releases.Load(); got != 1 {
					t.Errorf("released the activation resource %d times", got)
				}
			})
			refusesBusiness := func(stage string) {
				t.Helper()
				if _, err := command.CallCommand(ctx, session, "activation-probe", struct{}{}); err == nil {
					t.Errorf("%s accepted a command", stage)
				}
				if result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: toolName}); err == nil && !result.IsError {
					t.Errorf("%s accepted a Tool call", stage)
				}
			}
			refusesBusiness("before setup")
			if err := SetUp(ctx, session, []SetupContribution{}, sdk.ParamsBase{}); err != nil {
				t.Fatal(err)
			}
			refusesBusiness("after setup")
			if err := Activate(ctx, session); scenario.startError != nil {
				if err == nil {
					t.Fatal("failed startup was accepted")
				}
				if got := resource.releases.Load(); got != 1 {
					t.Errorf("failed startup left its resource open: releases=%d", got)
				}
				refusesBusiness("after failed startup")
				if got := calls.Load(); got != 0 {
					t.Errorf("executed %d calls without successful activation", got)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if err := Activate(ctx, session); err != nil {
					t.Fatal(err)
				}
				if got := resource.starts.Load(); got != 1 {
					t.Errorf("started the activation resource %d times", got)
				}
				if value, err := command.CallCommand(ctx, session, "activation-probe", struct{}{}); err != nil || !value {
					t.Fatalf("activated command = %t, %v", value, err)
				}
				if result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: toolName}); err != nil || result.IsError {
					t.Fatalf("activated Tool call = %+v, %v", result, err)
				}
				if got := calls.Load(); got != 2 {
					t.Errorf("executed %d calls, want two after activation", got)
				}
			}
		})
	}
}
