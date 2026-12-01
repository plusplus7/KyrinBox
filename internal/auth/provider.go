// Package auth keeps external OAuth tokens transient and resolves stable provider subjects.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"io"
	"net/http"
)

type Identity struct{ Subject, Name, AvatarURL string }
type Provider interface {
	AuthorizationURL(state, nonce, challenge string) string
	Identity(ctx context.Context, code, nonce, verifier string) (Identity, error)
}
type GoogleProvider struct {
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func Google(ctx context.Context, id, secret, callback string) (Provider, error) {
	return google(ctx, id, secret, callback, "https://accounts.google.com")
}
func google(ctx context.Context, id, secret, callback, issuer string) (Provider, error) {
	if id == "" || secret == "" || callback == "" {
		return nil, errors.New("missing Google configuration")
	}
	p, e := oidc.NewProvider(ctx, issuer)
	if e != nil {
		return nil, e
	}
	return &GoogleProvider{config: oauth2.Config{ClientID: id, ClientSecret: secret, RedirectURL: callback, Endpoint: p.Endpoint(), Scopes: []string{oidc.ScopeOpenID}}, verifier: p.Verifier(&oidc.Config{ClientID: id})}, nil
}
func (p *GoogleProvider) AuthorizationURL(state, nonce, challenge string) string {
	return p.config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.SetAuthURLParam("code_challenge", challenge), oauth2.SetAuthURLParam("code_challenge_method", "S256"))
}
func (p *GoogleProvider) Identity(ctx context.Context, code, nonce, verifier string) (Identity, error) {
	token, e := p.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if e != nil {
		return Identity{}, errors.New("Google authorization failed")
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("missing identity token")
	}
	v, e := p.verifier.Verify(ctx, raw)
	if e != nil || v.Nonce != nonce || v.Subject == "" {
		return Identity{}, errors.New("invalid Google issuer, audience, nonce or signature")
	}
	return Identity{Subject: v.Subject}, nil
}

type GitHubProvider struct {
	Config  oauth2.Config
	UserURL string
}

func GitHub(id, secret, callback string) Provider {
	return &GitHubProvider{Config: oauth2.Config{ClientID: id, ClientSecret: secret, RedirectURL: callback, Scopes: []string{"read:user"}, Endpoint: oauth2.Endpoint{AuthURL: "https://github.com/login/oauth/authorize", TokenURL: "https://github.com/login/oauth/access_token"}}, UserURL: "https://api.github.com/user"}
}
func (p *GitHubProvider) AuthorizationURL(state, nonce, challenge string) string {
	return p.Config.AuthCodeURL(state, oauth2.SetAuthURLParam("code_challenge", challenge), oauth2.SetAuthURLParam("code_challenge_method", "S256"))
}
func (p *GitHubProvider) Identity(ctx context.Context, code, nonce, verifier string) (Identity, error) {
	token, e := p.Config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if e != nil {
		return Identity{}, errors.New("GitHub authorization failed")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", p.UserURL, nil)
	if e != nil {
		return Identity{}, e
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	client := p.Config.Client(ctx, token)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("provider redirect rejected") }
	response, e := client.Do(req)
	if e != nil {
		return Identity{}, errors.New("GitHub identity failed")
	}
	defer response.Body.Close()
	var v struct {
		ID json.Number `json:"id"`
	}
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&v) != nil {
		return Identity{}, errors.New("invalid GitHub identity")
	}
	n, e := v.ID.Int64()
	if e != nil || n <= 0 {
		return Identity{}, errors.New("missing GitHub stable ID")
	}
	return Identity{Subject: fmt.Sprint(n)}, nil
}
