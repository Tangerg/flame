package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

func TestHandleRetirementAndReceiptSurviveBackendExitTogether(t *testing.T) {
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
	interrupted := openProvider(t, data)
	opened := openChat(t, interrupted, "openai-compatible", upstream.URL)
	call, err := modelprovider.CallMethod()
	if err != nil {
		t.Fatal(err)
	}
	retire, err := modelprovider.CloseMethod()
	if err != nil {
		t.Fatal(err)
	}
	request := providerRequest(opened.Handle)
	// Ending the in-flight calls stands in for the backend exit that abandons them.
	inFlight, exit := context.WithCancel(ctx)
	defer exit()
	// activeDone reports whether the abandoned exchange still claimed a response.
	activeDone, closeDone := make(chan bool, 1), make(chan error, 1)
	go func() {
		result, err := call.Command(inFlight, interrupted.service, "active-exchange", request)
		activeDone <- err == nil && result.Failure == nil
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the accepted exchange never reached the provider")
	}
	const interruptedClose = "interrupted-close"
	go func() {
		_, err := retire.Command(inFlight, interrupted.service, interruptedClose, opened.Handle)
		closeDone <- err
	}()
	for attempt := 1; ; attempt++ {
		result, err := call.Command(ctx, interrupted.service, fmt.Sprintf("probe-%d", attempt), request)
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
	if _, found, err := providerReceipt(ctx, interrupted, retire, interruptedClose, opened.Handle); err != nil || found {
		t.Fatalf("retirement was confirmed while an accepted exchange was still active: found=%t, err=%v", found, err)
	}
	exit()
	select {
	case responded := <-activeDone:
		if responded {
			t.Fatal("an abandoned exchange reported a response")
		}
	case <-ctx.Done():
		t.Fatal("the abandoned exchange did not return after its call ended")
	}
	select {
	case err := <-closeDone:
		if err == nil {
			t.Fatal("an interrupted retirement reported success")
		}
	case <-ctx.Done():
		t.Fatal("the interrupted retirement did not return after its call ended")
	}

	interrupted.stop()
	owner := openProvider(t, data)
	if _, found, err := providerReceipt(ctx, owner, retire, interruptedClose, opened.Handle); err != nil || found {
		t.Fatalf("interrupted retirement receipt: found=%t, err=%v", found, err)
	}
	if result, err := call.Command(ctx, owner.service, "exchange-after-exit", request); err != nil || result.Failure != nil || result.Response == nil {
		t.Fatalf("retirement changed the handle without committing its receipt: %+v, %v", result, err)
	}

	const completed = "confirmed-close"
	if _, err := retire.Command(ctx, owner.service, completed, opened.Handle); err != nil {
		t.Fatal(err)
	}
	owner.stop()
	owner = openProvider(t, data)
	if _, found, err := providerReceipt(ctx, owner, retire, completed, opened.Handle); err != nil || !found {
		t.Fatalf("retirement committed without a recoverable receipt: found=%t, err=%v", found, err)
	}
	before := exchanges.Load()
	result, err := call.Command(ctx, owner.service, "examine-retired-handle", request)
	if err != nil || result.Failure == nil || result.Failure.Execution != coreinvocation.FailureNotExecuted || exchanges.Load() != before {
		t.Fatalf("retired handle admitted work: %+v, %v", result, err)
	}
}
