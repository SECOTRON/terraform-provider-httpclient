// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/icholy/digest"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// Auth selects how requests are authenticated. At most one field may be set.
type Auth struct {
	BearerToken string
	Basic       *Basic
	Digest      *Digest
	OAuth2      *OAuth2
	SigV4       *SigV4
}

// Basic is HTTP basic authentication.
type Basic struct{ Username, Password string }

// Digest is HTTP digest authentication.
type Digest struct{ Username, Password string }

// digestTransport answers digest challenges, but only from the configured host.
type digestTransport struct {
	host          string
	plain, answer http.RoundTripper
}

func newDigest(d Digest, host string, plain http.RoundTripper) http.RoundTripper {
	return &digestTransport{host: host, plain: plain,
		answer: &digest.Transport{Username: d.Username, Password: d.Password, Transport: plain}}
}

func (d *digestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != d.host || req.Header.Get("Authorization") != "" {
		return d.plain.RoundTrip(req)
	}
	return d.answer.RoundTrip(req)
}

// OAuth2 is the client credentials grant.
type OAuth2 struct {
	TokenURL, ClientID, ClientSecret string
	Scopes                           []string
}

type authenticator interface {
	authorize(req *http.Request, body []byte) error
}

type authFunc func(req *http.Request, body []byte) error

func (f authFunc) authorize(req *http.Request, body []byte) error { return f(req, body) }

func (c *Client) newAuthenticator(transport http.RoundTripper) (authenticator, error) {
	a := c.cfg.Auth
	count := 0
	for _, set := range []bool{a.BearerToken != "", a.Basic != nil, a.Digest != nil, a.OAuth2 != nil, a.SigV4 != nil} {
		if set {
			count++
		}
	}
	if count > 1 {
		return nil, errors.New("only one authentication method can be used")
	}
	switch {
	case a.BearerToken != "":
		return authFunc(func(req *http.Request, _ []byte) error {
			req.Header.Set("Authorization", "Bearer "+a.BearerToken)
			return nil
		}), nil
	case a.Basic != nil:
		return authFunc(func(req *http.Request, _ []byte) error {
			req.SetBasicAuth(a.Basic.Username, a.Basic.Password)
			return nil
		}), nil
	case a.OAuth2 != nil:
		grant := clientcredentials.Config{
			TokenURL: a.OAuth2.TokenURL, ClientID: a.OAuth2.ClientID, ClientSecret: a.OAuth2.ClientSecret, Scopes: a.OAuth2.Scopes,
		}
		// The source outlives single requests, so it cannot use their context.
		ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: transport, Timeout: c.cfg.Timeout})
		source := grant.TokenSource(ctx)
		return authFunc(func(req *http.Request, _ []byte) error {
			token, err := source.Token()
			if err != nil {
				return fmt.Errorf("getting an OAuth2 token: %w", cleanError(err))
			}
			c.remember("oauth2", token.AccessToken)
			token.SetAuthHeader(req)
			return nil
		}), nil
	case a.SigV4 != nil:
		return c.newSigV4(*a.SigV4)
	}
	return authFunc(func(*http.Request, []byte) error { return nil }), nil
}
