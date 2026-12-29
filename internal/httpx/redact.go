// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	maxShown  = 2048
	minSecret = 4
	mask      = "***"
)

// harmless lists headers whose values are not secret.
var harmless = map[string]bool{"accept": true, "content-type": true, "user-agent": true, "host": true}

// remember stores secrets obtained while running, replacing those under the same name.
func (c *Client) remember(name string, secrets ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.learned == nil {
		c.learned = map[string][]string{}
	}
	c.learned[name] = secrets
}

func (c *Client) secrets() []string {
	out := []string{c.cfg.Auth.BearerToken}
	if b := c.cfg.Auth.Basic; b != nil {
		out = append(out, b.Password, base64.StdEncoding.EncodeToString([]byte(b.Username+":"+b.Password)))
	}
	if o := c.cfg.Auth.OAuth2; o != nil {
		out = append(out, o.ClientSecret)
	}
	if d := c.cfg.Auth.Digest; d != nil {
		out = append(out, d.Password)
	}
	if s := c.cfg.Auth.SigV4; s != nil {
		out = append(out, s.SecretAccessKey, s.SessionToken)
	}
	if p := c.cfg.Proxy; p != nil {
		for _, s := range []string{p.HTTP, p.HTTPS} {
			if u, err := url.Parse(s); err == nil && u.User != nil {
				password, _ := u.User.Password()
				out = append(out, password)
			}
		}
	}
	out = append(out, HeaderSecrets(c.cfg.Headers)...)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.learned {
		out = append(out, s...)
	}
	return out
}

// HeaderSecrets returns the header values to hide, with and without a leading
// scheme such as "Bearer".
func HeaderSecrets(headers map[string]string) []string {
	var out []string
	for k, v := range headers {
		if harmless[strings.ToLower(k)] {
			continue
		}
		out = append(out, v)
		if _, rest, ok := strings.Cut(v, " "); ok {
			out = append(out, rest)
		}
	}
	return out
}

// Redact hides known secrets and extra values in s, then shortens it. Values
// under four characters are left alone, because hiding them would garble text.
func (c *Client) Redact(s string, extra ...string) string {
	forms := map[string]bool{}
	for _, secret := range append(c.secrets(), extra...) {
		if len(secret) < minSecret {
			continue
		}
		quoted, _ := json.Marshal(secret)
		for _, form := range []string{secret, string(quoted[1 : len(quoted)-1]), url.QueryEscape(secret), url.PathEscape(secret)} {
			forms[form] = true
		}
	}
	ordered := make([]string, 0, len(forms))
	for f := range forms {
		ordered = append(ordered, f)
	}
	// Longest first, so that no secret survives as the remainder of a shorter one.
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i]) != len(ordered[j]) {
			return len(ordered[i]) > len(ordered[j])
		}
		return ordered[i] < ordered[j]
	})
	for _, f := range ordered {
		s = strings.ReplaceAll(s, f, mask)
	}
	if len(s) <= maxShown {
		return s
	}
	end := maxShown
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + "…"
}
