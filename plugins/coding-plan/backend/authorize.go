package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Tangerg/flame/plugins/coding-plan/internal/account"
	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

type authorization struct {
	selected                                 registration
	hostID, state, nonce, verifier, redirect string
	server                                   *http.Server
	expiry                                   *time.Timer
}

func (a *accounts) close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending == nil {
		return nil
	}
	current := a.pending
	a.pending = nil
	current.expiry.Stop()
	return current.server.Close()
}

func (a *accounts) authorize(ctx context.Context, selection account.Selection) (account.Authorization, error) {
	if err := requireHuman(ctx); err != nil {
		return account.Authorization{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.read()
	if err != nil {
		return account.Authorization{}, err
	}
	if c.Active != nil {
		return account.Authorization{}, &frame.Refusal{Code: "signed_in", Message: "chatgpt: sign out before switching accounts"}
	}
	var selected registration
	if selection.Registration != "" {
		selected, err = c.find(selection.Registration)
		if err != nil {
			return account.Authorization{}, err
		}
	}
	if c.HostID == "" {
		c.HostID = "urn:uuid:" + uuid.NewString()
		if err := a.save(c); err != nil {
			return account.Authorization{}, err
		}
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return account.Authorization{}, err
	}
	if a.pending != nil {
		a.pending.expiry.Stop()
		a.pending.server.Close()
	}
	host := listener.Addr().String()
	p := &authorization{
		selected: selected, hostID: c.HostID, state: rand.Text(), nonce: rand.Text(), verifier: oauth2.GenerateVerifier(),
		redirect: "http://" + host + "/auth/callback",
	}
	p.server = &http.Server{Addr: host, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.callback(p, w, r) })}
	a.pending = p
	p.expiry = time.AfterFunc(5*time.Minute, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.pending == p {
			a.pending = nil
			p.server.Close()
		}
	})
	go func() {
		if err := p.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.pending == p {
				a.pending = nil
				p.expiry.Stop()
			}
		}
	}()
	q := url.Values{
		"response_type": {"code"}, "redirect_uri": {p.redirect}, "state": {p.state}, "nonce": {p.nonce},
		"scope": {"openid profile email offline_access resource.invoke " + planScope}, "resource": {openAIResource},
		"ext_agent_host_id": {p.hostID}, "code_challenge": {oauth2.S256ChallengeFromVerifier(p.verifier)}, "code_challenge_method": {"S256"},
	}
	if selected.ID == "" {
		q.Set("client_id", dynamicClient)
		q.Set("agent_name_hint", "Flame")
	} else {
		q.Set("client_id", selected.ClientID)
	}
	return account.Authorization{URL: openAIAuth + "/api/accounts/authorize?" + q.Encode()}, nil
}

func (a *accounts) callback(p *authorization, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || r.Method != http.MethodGet || r.Host != p.server.Addr || r.URL.EscapedPath() != "/auth/callback" || query.Get("state") != p.state {
		http.Error(w, "Invalid sign-in callback.", http.StatusBadRequest)
		return
	}
	for _, values := range query {
		if len(values) != 1 {
			http.Error(w, "Ambiguous callback.", http.StatusBadRequest)
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending != p {
		http.Error(w, "Sign-in expired.", http.StatusGone)
		return
	}
	a.pending = nil
	p.expiry.Stop()
	defer func() { go p.server.Shutdown(context.Background()) }()
	if query.Has("iss") && query.Get("iss") != openAIAuth {
		http.Error(w, "Invalid authorization issuer.", http.StatusBadRequest)
		return
	}
	if query.Has("error") {
		http.Error(w, "Authorization declined. Return to Flame to try again.", http.StatusForbidden)
		return
	}
	clientID := query.Get("client_id")
	if p.selected.ID != "" && !query.Has("client_id") {
		clientID = p.selected.ClientID
	}
	if clientID == "" || strings.TrimSpace(clientID) != clientID || clientID == dynamicClient ||
		(p.selected.ID != "" && p.selected.ClientID != clientID) || query.Get("code") == "" {
		http.Error(w, "Invalid ChatGPT registration.", http.StatusBadRequest)
		return
	}
	if err := a.connect(r.Context(), p, clientID, query.Get("code")); err != nil {
		http.Error(w, "Unable to verify ChatGPT identity or plan permission. Return to Flame to try again.", http.StatusForbidden)
		return
	}
	fmt.Fprintln(w, "Signed in with ChatGPT. Return to Flame to use your plan.")
}
