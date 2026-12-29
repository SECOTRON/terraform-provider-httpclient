// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpproxy"
)

// Proxy replaces the standard proxy environment variables. Unlike those, it also
// applies to requests to the local machine.
type Proxy struct{ HTTP, HTTPS, NoProxy string }

func (p *Proxy) parse() (httpURL, httpsURL *url.URL, err error) {
	parse := func(s string) (*url.URL, error) {
		if s == "" {
			return nil, nil
		}
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return nil, errors.New("a proxy must be a URL such as http://proxy.example.com:8080")
		}
		return u, nil
	}
	if httpURL, err = parse(p.HTTP); err != nil {
		return nil, nil, err
	}
	httpsURL, err = parse(p.HTTPS)
	return httpURL, httpsURL, err
}

func proxyFunc(p *Proxy) (func(*http.Request) (*url.URL, error), error) {
	if p == nil {
		env := httpproxy.FromEnvironment().ProxyFunc()
		return func(r *http.Request) (*url.URL, error) { return env(r.URL) }, nil
	}
	forHTTP, forHTTPS, err := p.parse()
	if err != nil {
		return nil, err
	}
	library := (&httpproxy.Config{HTTPProxy: p.HTTP, HTTPSProxy: p.HTTPS, NoProxy: p.NoProxy}).ProxyFunc()
	return func(r *http.Request) (*url.URL, error) {
		// The library never proxies the local machine, so decide that here.
		if !isLocal(r.URL.Hostname()) {
			return library(r.URL)
		}
		if excluded(r.URL, p.NoProxy) {
			return nil, nil
		}
		if r.URL.Scheme == "https" {
			return forHTTPS, nil
		}
		return forHTTP, nil
	}, nil
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()
}

func excluded(u *url.URL, noProxy string) bool {
	for _, entry := range strings.Split(noProxy, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if entry == "*" || strings.EqualFold(entry, u.Hostname()) || strings.EqualFold(entry, u.Host) {
			return true
		}
		if _, network, err := net.ParseCIDR(entry); err == nil && network.Contains(net.ParseIP(u.Hostname())) {
			return true
		}
	}
	return false
}
