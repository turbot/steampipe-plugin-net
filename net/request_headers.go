package net

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
)

// configuredHeaders are net_http_request headers that come from the connection
// config (request_headers_from_env) rather than from the query.
type configuredHeaders struct {
	// canonical header name -> value read from the environment
	values   map[string]string
	prefixes []*url.URL
}

// newConfiguredHeaders resolves request_headers_from_env against the
// environment. It returns nil when no header is configured.
//
// It fails closed: headers without request_headers_url_prefixes, a prefix that
// is not an absolute http(s) URL, or an unset or empty environment variable
// are errors rather than a request sent without, or with, the header.
func newConfiguredHeaders(config netConfig, lookupEnv func(string) (string, bool)) (*configuredHeaders, error) {
	if len(config.RequestHeadersFromEnv) == 0 {
		if len(config.RequestHeadersURLPrefixes) > 0 {
			return nil, errors.New("request_headers_url_prefixes is set but request_headers_from_env is not")
		}
		return nil, nil
	}
	if len(config.RequestHeadersURLPrefixes) == 0 {
		return nil, errors.New("request_headers_from_env needs request_headers_url_prefixes, so that the headers are only sent to the URLs they are meant for")
	}

	prefixes := make([]*url.URL, 0, len(config.RequestHeadersURLPrefixes))
	for _, raw := range config.RequestHeadersURLPrefixes {
		prefix, err := url.Parse(raw)
		if err != nil || (prefix.Scheme != "http" && prefix.Scheme != "https") || prefix.Host == "" {
			return nil, fmt.Errorf("request_headers_url_prefixes: %q is not an absolute http or https URL", raw)
		}
		prefixes = append(prefixes, prefix)
	}

	// Sorted, so that the first error reported does not depend on map order.
	names := make([]string, 0, len(config.RequestHeadersFromEnv))
	for name := range config.RequestHeadersFromEnv {
		names = append(names, name)
	}
	sort.Strings(names)

	values := make(map[string]string, len(names))
	for _, name := range names {
		envVar := config.RequestHeadersFromEnv[name]
		value, ok := lookupEnv(envVar)
		if !ok || value == "" {
			return nil, fmt.Errorf("request_headers_from_env: environment variable %q for request header %q is not set", envVar, name)
		}
		values[http.CanonicalHeaderKey(name)] = value
	}

	return &configuredHeaders{values: values, prefixes: prefixes}, nil
}

// configuredHeadersFromConnection reads the connection's configured headers
// from the plugin's environment.
func configuredHeadersFromConnection(config netConfig) (*configuredHeaders, error) {
	return newConfiguredHeaders(config, os.LookupEnv)
}

// matches reports whether u lies under one of the URL prefixes: same scheme,
// host and port, and a path equal to or below the prefix's path. Paths are
// compared after cleaning, so `/api/../admin` does not pass for `/api`.
func (c *configuredHeaders) matches(u *url.URL) bool {
	if c == nil || u == nil {
		return false
	}
	for _, p := range c.prefixes {
		if !strings.EqualFold(u.Scheme, p.Scheme) || hostPort(u) != hostPort(p) {
			continue
		}
		prefixPath := strings.TrimSuffix(path.Clean("/"+p.Path), "/")
		if prefixPath == "" {
			return true
		}
		urlPath := path.Clean("/" + u.Path)
		if urlPath == prefixPath || strings.HasPrefix(urlPath, prefixPath+"/") {
			return true
		}
	}
	return false
}

// hostPort is the lowercased host with an explicit port, the scheme's default
// one when the URL has none.
func hostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	return strings.ToLower(u.Hostname()) + ":" + port
}

// apply sets the configured headers on req when its URL matches, except a
// header the query already set, which wins. It returns the names it set.
func (c *configuredHeaders) apply(req *http.Request) []string {
	if c == nil || !c.matches(req.URL) {
		return nil
	}
	names := make([]string, 0, len(c.values))
	for name := range c.values {
		names = append(names, name)
	}
	sort.Strings(names)

	var set []string
	for _, name := range names {
		if _, fromQuery := req.Header[name]; fromQuery {
			continue
		}
		req.Header.Set(name, c.values[name])
		set = append(set, name)
	}
	return set
}

// redirectPolicy is the client's CheckRedirect. Besides honouring
// follow_redirects and the default limit of 10 redirects, it removes the
// configured headers from a redirect that leaves the URL prefixes: Go only
// strips a few well-known headers, such as Authorization, on a cross-host
// redirect, and would forward a custom one, such as an API key header.
func redirectPolicy(followRedirects bool, c *configuredHeaders, set []string) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if !followRedirects {
			return http.ErrUseLastResponse
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if len(set) > 0 && !c.matches(req.URL) {
			for _, name := range set {
				req.Header.Del(name)
			}
		}
		return nil
	}
}

// redactedHeaders returns a copy of h safe to log: the configured headers'
// values are replaced.
func redactedHeaders(h http.Header, c *configuredHeaders) http.Header {
	out := h.Clone()
	if c == nil {
		return out
	}
	for name := range c.values {
		if _, ok := out[name]; ok {
			out[name] = []string{"REDACTED"}
		}
	}
	return out
}
