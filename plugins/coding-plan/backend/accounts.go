package main

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Tangerg/flame/plugins/coding-plan/internal/account"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/google/uuid"
)

const sessionPrefix = "flame-chatgpt-"

type registration struct {
	ID       string `json:"id"`
	ClientID string `json:"client_id"`
	Subject  string `json:"subject"`
	Label    string `json:"label"`
}

type activeSession struct {
	Registration string    `json:"registration"`
	Reference    string    `json:"reference"`
	Tokens       grant     `json:"tokens"`
	Expiry       time.Time `json:"expires_at"`
}

type credentials struct {
	HostID   string         `json:"ext_agent_host_id"`
	Accounts []registration `json:"accounts"`
	Active   *activeSession `json:"active,omitzero"`
}

func (c credentials) find(id string) (registration, error) {
	for _, entry := range c.Accounts {
		if entry.ID == id {
			return entry, nil
		}
	}
	return registration{}, modelprovider.CredentialRejected
}

// The backend holds the installation directory lease. Serialize callback,
// refresh and sign-out so each rotation consumes exactly one refresh token.
type accounts struct {
	mu      sync.Mutex
	path    string
	pending *authorization
}

func (a *accounts) read() (credentials, error) {
	raw, err := os.ReadFile(a.path)
	if errors.Is(err, os.ErrNotExist) {
		return credentials{}, nil
	}
	if err != nil {
		return credentials{}, err
	}
	var c credentials
	if json.Unmarshal(raw, &c) != nil || c.HostID == "" {
		return credentials{}, errors.New("chatgpt: unreadable account file")
	}
	return c, nil
}

func (a *accounts) save(c credentials) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return errors.New("chatgpt: invalid account record")
	}
	file, err := os.CreateTemp(filepath.Dir(a.path), ".chatgpt-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), a.path)
}

func (a *accounts) connect(ctx context.Context, attempt *authorization, clientID, code string) error {
	c, err := a.read()
	if err != nil {
		return err
	}
	if c.Active != nil || c.HostID != attempt.hostID {
		return modelprovider.CredentialRejected
	}
	tokens, err := exchange(ctx, clientID, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {attempt.redirect}, "code_verifier": {attempt.verifier},
	}, "")
	if err != nil {
		return err
	}
	id, err := verifyIdentity(ctx, tokens.IDToken, clientID, attempt.nonce)
	if err != nil {
		return err
	}
	entry := attempt.selected
	if entry.ID != "" {
		if entry.ClientID != clientID || entry.Subject != id.Subject {
			return modelprovider.CredentialRejected
		}
	} else {
		for _, other := range c.Accounts {
			if other.ClientID == clientID {
				return modelprovider.CredentialRejected
			}
		}
		label := fmt.Sprintf("ChatGPT #%d", len(c.Accounts)+1)
		if id.Email != "" {
			label += " · " + id.Email
		}
		entry = registration{ID: uuid.NewString(), ClientID: clientID, Subject: id.Subject, Label: label}
		c.Accounts = append(c.Accounts, entry)
	}
	c.Active = &activeSession{Registration: entry.ID, Reference: sessionPrefix + rand.Text(), Tokens: tokens, Expiry: time.Now().Add(time.Duration(tokens.Seconds) * time.Second)}
	return a.save(c)
}

func (a *accounts) access(ctx context.Context, reference string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.read()
	if err != nil {
		return "", err
	}
	s := c.Active
	if s == nil || reference == "" || s.Reference != reference {
		return "", modelprovider.CredentialRejected
	}
	if time.Until(s.Expiry) > time.Minute {
		return s.Tokens.Access, nil
	}
	entry, err := c.find(s.Registration)
	if err != nil {
		return "", err
	}
	replacement, err := exchange(ctx, entry.ClientID, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {s.Tokens.Refresh}}, s.Tokens.Scope)
	if errors.Is(err, errRefreshEnded) || errors.Is(err, modelprovider.NotEntitled) {
		c.Active = nil
		if err := a.save(c); err != nil {
			return "", err
		}
		if errors.Is(err, errRefreshEnded) {
			return "", modelprovider.CredentialRejected
		}
	}
	if err != nil {
		return "", err
	}
	// The verified registration owns the identity. A refresh never selects
	// a different account or replaces the validated sign-in ID token.
	replacement.IDToken = s.Tokens.IDToken
	s.Tokens = replacement
	s.Expiry = time.Now().Add(time.Duration(replacement.Seconds) * time.Second)
	if err := a.save(c); err != nil {
		return "", err
	}
	return replacement.Access, nil
}

func requireHuman(ctx context.Context) error {
	inv, ok := framecall.InvocationFrom(ctx)
	if !ok || inv.Origin != extension.Human {
		return &frame.Refusal{Code: "human_required", Message: "chatgpt: account access requires a human"}
	}
	return nil
}

func (a *accounts) status(ctx context.Context, _ struct{}) (account.State, error) {
	if err := requireHuman(ctx); err != nil {
		return account.State{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.read()
	if err != nil {
		return account.State{}, err
	}
	state := account.State{Pending: a.pending != nil, Registrations: []account.Registration{}}
	for _, entry := range c.Accounts {
		state.Registrations = append(state.Registrations, account.Registration{ID: entry.ID, Label: entry.Label})
	}
	if c.Active != nil {
		state.Active = c.Active.Registration
		state.Reference = c.Active.Reference
	}
	return state, nil
}

func (a *accounts) disconnect(ctx context.Context, reference string) (account.Disconnect, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.read()
	if err != nil {
		return account.Disconnect{}, err
	}
	if c.Active == nil || reference == "" || c.Active.Reference != reference {
		return account.Disconnect{}, &frame.Refusal{Code: "stale_session", Message: "chatgpt: session has changed"}
	}
	entry, err := c.find(c.Active.Registration)
	if err != nil {
		return account.Disconnect{}, err
	}
	revoked := revoke(ctx, entry.ClientID, c.Active.Tokens.Refresh)
	c.Active = nil
	return account.Disconnect{Revoked: revoked}, a.save(c)
}

func (a *accounts) methods(db sqlite.Database) ([]frame.Implementation, error) {
	status, e1 := account.Status()
	start, e2 := account.Start()
	signOut, e3 := account.SignOut()
	if err := errors.Join(e1, e2, e3); err != nil {
		return nil, err
	}
	read, e1 := status.ImplementQuery(a.status)
	begin, e2 := start.ImplementQuery(a.authorize)
	end, e3 := signOut.ImplementInvocation(func(ctx context.Context, inv frame.Invocation, session account.Session) (account.Disconnect, error) {
		if err := requireHuman(ctx); err != nil {
			return account.Disconnect{}, err
		}
		return pluginstorage.Perform(ctx, db, inv, nil, pluginstorage.External[account.Disconnect]{
			Run: func(ctx context.Context) (pluginstorage.CommandPlan[account.Disconnect], error) {
				result, err := a.disconnect(ctx, session.Reference)
				if err != nil {
					return pluginstorage.CommandPlan[account.Disconnect]{}, err
				}
				return pluginstorage.NewCommandPlan(result, nil)
			},
		})
	})
	return []frame.Implementation{read, begin, end}, errors.Join(e1, e2, e3)
}
