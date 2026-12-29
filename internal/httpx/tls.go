// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"

	"golang.org/x/net/http/httpproxy"
)

// TLS holds certificates in PEM form. An empty CACertPEM uses the system's.
type TLS struct {
	CACertPEM, ClientCertPEM, ClientKeyPEM string
	InsecureSkipVerify                     bool
}

func newTransport(cfg Config) (*http.Transport, error) {
	conf := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: cfg.TLS.InsecureSkipVerify} //nolint:gosec // the user asked for it
	if cfg.TLS.CACertPEM != "" {
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(cfg.TLS.CACertPEM)) {
			return nil, errors.New("the CA certificate contains no PEM certificate")
		}
		conf.RootCAs = pool
	}
	if cfg.TLS.ClientCertPEM != "" || cfg.TLS.ClientKeyPEM != "" {
		pair, err := tls.X509KeyPair([]byte(cfg.TLS.ClientCertPEM), []byte(cfg.TLS.ClientKeyPEM))
		if err != nil {
			return nil, errors.New("the client certificate and key are not a valid PEM pair")
		}
		conf.Certificates = []tls.Certificate{pair}
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = conf
	proxy := httpproxy.FromEnvironment().ProxyFunc()
	t.Proxy = func(r *http.Request) (*url.URL, error) { return proxy(r.URL) }
	return t, nil
}

// permanent reports errors that trying again cannot fix.
func permanent(err error) bool {
	var cert *tls.CertificateVerificationError
	return errors.Is(err, errRedirect) || errors.As(err, &cert)
}
