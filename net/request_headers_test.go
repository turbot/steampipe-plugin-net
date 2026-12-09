package net

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func envOf(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return u
}

func TestNewConfiguredHeaders(t *testing.T) {
	env := envOf(map[string]string{"API_KEY": "sk-test", "EMPTY": ""})
	tests := []struct {
		name    string
		config  netConfig
		wantErr string
		want    map[string]string
	}{
		{name: "nothing configured", config: netConfig{}},
		{
			name:   "header from env, name canonicalized",
			config: netConfig{RequestHeadersFromEnv: map[string]string{"x-api-key": "API_KEY"}, RequestHeadersURLPrefixes: []string{"https://api.example.com/"}},
			want:   map[string]string{"X-Api-Key": "sk-test"},
		},
		{
			name:    "headers without prefixes",
			config:  netConfig{RequestHeadersFromEnv: map[string]string{"x-api-key": "API_KEY"}},
			wantErr: "needs request_headers_url_prefixes",
		},
		{
			name:    "prefixes without headers",
			config:  netConfig{RequestHeadersURLPrefixes: []string{"https://api.example.com/"}},
			wantErr: "request_headers_from_env is not",
		},
		{
			name:    "relative prefix",
			config:  netConfig{RequestHeadersFromEnv: map[string]string{"x-api-key": "API_KEY"}, RequestHeadersURLPrefixes: []string{"api.example.com/"}},
			wantErr: "not an absolute http or https URL",
		},
		{
			name:    "non-http prefix",
			config:  netConfig{RequestHeadersFromEnv: map[string]string{"x-api-key": "API_KEY"}, RequestHeadersURLPrefixes: []string{"ftp://api.example.com/"}},
			wantErr: "not an absolute http or https URL",
		},
		{
			name:    "unset environment variable",
			config:  netConfig{RequestHeadersFromEnv: map[string]string{"x-api-key": "MISSING"}, RequestHeadersURLPrefixes: []string{"https://api.example.com/"}},
			wantErr: `environment variable "MISSING" for request header "x-api-key" is not set`,
		},
		{
			name:    "empty environment variable",
			config:  netConfig{RequestHeadersFromEnv: map[string]string{"x-api-key": "EMPTY"}, RequestHeadersURLPrefixes: []string{"https://api.example.com/"}},
			wantErr: `environment variable "EMPTY"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := newConfiguredHeaders(tt.config, env)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want one containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("got %+v, want nil", got)
				}
				return
			}
			if !reflect.DeepEqual(got.values, tt.want) {
				t.Fatalf("values = %v, want %v", got.values, tt.want)
			}
		})
	}
}

func TestConfiguredHeadersMatches(t *testing.T) {
	c := &configuredHeaders{prefixes: []*url.URL{
		mustParse(t, "https://api.example.com/v1/"),
		mustParse(t, "http://other.example.com"),
	}}
	tests := map[string]bool{
		"https://api.example.com/v1":                 true,
		"https://api.example.com/v1/keys?page=2":     true,
		"https://API.example.com:443/v1/keys":        true,
		"https://api.example.com/v10/keys":           false, // not on a path segment boundary
		"https://api.example.com/v1/../admin":        false, // cleaned before matching
		"https://api.example.com/":                   false,
		"http://api.example.com/v1/keys":             false, // scheme differs
		"https://api.example.com:8443/v1/keys":       false, // port differs
		"https://api.example.com.evil.test/v1/keys":  false, // host suffix
		"https://evil.test/https://api.example.com/": false,
		"http://other.example.com/anything":          true,
		"http://other.example.com:80/":               true,
	}
	for raw, want := range tests {
		if got := c.matches(mustParse(t, raw)); got != want {
			t.Errorf("matches(%q) = %v, want %v", raw, got, want)
		}
	}
	var none *configuredHeaders
	if none.matches(mustParse(t, "https://api.example.com/v1/")) {
		t.Error("a nil configuredHeaders matched")
	}
}

func TestApplyLetsTheQueryWin(t *testing.T) {
	c := &configuredHeaders{
		values:   map[string]string{"X-Api-Key": "from-env", "Authorization": "Bearer from-env"},
		prefixes: []*url.URL{mustParse(t, "https://api.example.com/")},
	}
	req, _ := http.NewRequest("GET", "https://api.example.com/keys", nil)
	req = addRequestHeaders(req, map[string]interface{}{"authorization": "Bearer from-query"})
	set := c.apply(req)
	if !reflect.DeepEqual(set, []string{"X-Api-Key"}) {
		t.Fatalf("set = %v, want [X-Api-Key]", set)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer from-query" {
		t.Errorf("Authorization = %q, want the query's value", got)
	}
	if got := req.Header.Get("X-Api-Key"); got != "from-env" {
		t.Errorf("X-Api-Key = %q, want from-env", got)
	}

	other, _ := http.NewRequest("GET", "https://elsewhere.example.com/", nil)
	if set := c.apply(other); set != nil || other.Header.Get("X-Api-Key") != "" {
		t.Errorf("a non-matching URL got the configured headers: %v", other.Header)
	}
}

func TestRedactedHeaders(t *testing.T) {
	c := &configuredHeaders{values: map[string]string{"X-Api-Key": "sk-test"}}
	h := http.Header{"X-Api-Key": {"sk-test"}, "Accept": {"application/json"}}
	got := redactedHeaders(h, c)
	if got.Get("X-Api-Key") != "REDACTED" || got.Get("Accept") != "application/json" {
		t.Errorf("redacted = %v", got)
	}
	if h.Get("X-Api-Key") != "sk-test" {
		t.Error("redactedHeaders modified its input")
	}
}

// serve records the X-Api-Key each request carried, by path.
func serve(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, map[string]string) {
	t.Helper()
	seen := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.URL.Path] = r.Header.Get("X-Api-Key")
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, seen
}

func do(t *testing.T, c *configuredHeaders, followRedirects bool, target string) *http.Response {
	t.Helper()
	req, err := http.NewRequest("GET", target, nil)
	if err != nil {
		t.Fatal(err)
	}
	set := c.apply(req)
	client := &http.Client{CheckRedirect: redirectPolicy(followRedirects, c, set)}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res
}

func TestRedirectOutsideThePrefixesDropsTheHeaders(t *testing.T) {
	other, otherSeen := serve(t, func(w http.ResponseWriter, r *http.Request) {})
	api, apiSeen := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/start":
			http.Redirect(w, r, "/api/next", http.StatusFound)
		case "/api/next":
			http.Redirect(w, r, other.URL+"/landing", http.StatusFound)
		}
	})
	c := &configuredHeaders{
		values:   map[string]string{"X-Api-Key": "sk-test"},
		prefixes: []*url.URL{mustParse(t, api.URL+"/api/")},
	}

	do(t, c, true, api.URL+"/api/start")

	if apiSeen["/api/start"] != "sk-test" || apiSeen["/api/next"] != "sk-test" {
		t.Errorf("the API did not get the header on every hop: %v", apiSeen)
	}
	if key, ok := otherSeen["/landing"]; !ok || key != "" {
		t.Errorf("the redirect target outside the prefixes saw %q (reached: %v)", key, ok)
	}
}

func TestFollowRedirectsFalseStillStops(t *testing.T) {
	api, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	c := &configuredHeaders{
		values:   map[string]string{"X-Api-Key": "sk-test"},
		prefixes: []*url.URL{mustParse(t, api.URL)},
	}
	if res := do(t, c, false, api.URL+"/start"); res.StatusCode != http.StatusFound {
		t.Errorf("status = %d, want the 302 itself", res.StatusCode)
	}
}

func TestRedirectLoopStillStopsAfterTen(t *testing.T) {
	api, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	req, _ := http.NewRequest("GET", api.URL+"/loop", nil)
	client := &http.Client{CheckRedirect: redirectPolicy(true, nil, nil)}
	_, err := client.Do(req)
	if err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Errorf("error = %v, want the 10-redirect limit", err)
	}
}
