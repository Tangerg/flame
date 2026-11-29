package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/modelprovider"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

func TestHandleRetirementAndReceiptSurviveBackendExitTogether(t *testing.T) {
	binary := buildProviderBackend(t)
	started := make(chan struct{})
	allowReply := make(chan struct{})
	var exchanges atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if exchanges.Add(1) == 1 {
			close(started)
			select {
			case <-allowReply:
			case <-r.Context().Done():
				return
			}
		}
		writeChatReply(w)
	}))
	t.Cleanup(upstream.Close)
	defer close(allowReply)

	ctx, cancel := context.WithTimeout(providerContext(t), 10*time.Second)
	defer cancel()
	data := t.TempDir()
	interruptedSession, process := startProvider(t, binary, data)
	t.Cleanup(func() { _ = interruptedSession.Close() })
	opened := openChat(t, interruptedSession, "openai-compatible", upstream.URL)
	call, err := modelprovider.CallMethod()
	if err != nil {
		t.Fatal(err)
	}
	retire, err := modelprovider.CloseMethod()
	if err != nil {
		t.Fatal(err)
	}
	request := providerRequest(opened.Handle)
	calls := providerMethod(t, interruptedSession, call)
	closing := providerMethod(t, interruptedSession, retire)
	activeDone, closeDone := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := calls.CallCommand(ctx, "active-exchange", request)
		activeDone <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the accepted exchange never reached the provider")
	}
	const interrupted = "interrupted-close"
	go func() {
		_, err := closing.CallCommand(ctx, interrupted, opened.Handle)
		closeDone <- err
	}()
	for attempt := 1; ; attempt++ {
		result, err := calls.CallCommand(ctx, pluginmcp.CommandID(fmt.Sprintf("probe-%d", attempt)), request)
		if err != nil {
			t.Fatal(err)
		}
		if result.Failure != nil {
			if result.Failure.Execution != coreinvocation.FailureNotExecuted {
				t.Fatalf("new work was not fenced during retirement: %+v", result)
			}
			break
		}
	}
	if _, found, err := closing.ReadReceipt(ctx, interrupted, opened.Handle); err != nil || found {
		t.Fatalf("retirement was confirmed while an accepted exchange was still active: found=%t, err=%v", found, err)
	}
	if err := process.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := interruptedSession.Close(); err != nil {
		if _, killed := errors.AsType[*exec.ExitError](err); !killed {
			t.Fatal(err)
		}
	}
	for _, pending := range []<-chan error{activeDone, closeDone} {
		select {
		case err := <-pending:
			if err == nil {
				t.Fatal("an interrupted command reported success")
			}
		case <-ctx.Done():
			t.Fatal("an interrupted command did not return after backend exit")
		}
	}

	session, stop := connectProvider(t, binary, data)
	calls = providerMethod(t, session, call)
	closing = providerMethod(t, session, retire)
	if _, found, err := closing.ReadReceipt(ctx, interrupted, opened.Handle); err != nil || found {
		t.Fatalf("interrupted retirement receipt: found=%t, err=%v", found, err)
	}
	if result, err := calls.CallCommand(ctx, "exchange-after-exit", request); err != nil || result.Failure != nil || result.Response == nil {
		t.Fatalf("retirement changed the handle without committing its receipt: %+v, %v", result, err)
	}

	const completed = "confirmed-close"
	if _, err := closing.CallCommand(ctx, completed, opened.Handle); err != nil {
		t.Fatal(err)
	}
	stop()
	session, _ = connectProvider(t, binary, data)
	if _, found, err := providerMethod(t, session, retire).ReadReceipt(ctx, completed, opened.Handle); err != nil || !found {
		t.Fatalf("retirement committed without a recoverable receipt: found=%t, err=%v", found, err)
	}
	before := exchanges.Load()
	result, err := providerMethod(t, session, call).CallCommand(ctx, "examine-retired-handle", request)
	if err != nil || result.Failure == nil || result.Failure.Execution != coreinvocation.FailureNotExecuted || exchanges.Load() != before {
		t.Fatalf("retired handle admitted work: %+v, %v", result, err)
	}
}
