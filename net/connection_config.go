package net

import (
	"context"
	"time"

	"github.com/turbot/steampipe-plugin-sdk/v6/plugin"
)

type netConfig struct {
	Timeout   *int    `hcl:"timeout"`
	DNSServer *string `hcl:"dns_server"`

	// RequestHeadersFromEnv maps a request header name to the environment
	// variable holding its value, for net_http_request. The value is read from
	// the plugin's environment, so a secret such as an API token never has to
	// appear in a query or in this file.
	RequestHeadersFromEnv map[string]string `hcl:"request_headers_from_env,optional"`
	// RequestHeadersURLPrefixes limits where those headers are sent: only to
	// URLs under one of these prefixes (same scheme, host and port, and a path
	// at or below the prefix's path). Required with request_headers_from_env.
	RequestHeadersURLPrefixes []string `hcl:"request_headers_url_prefixes,optional"`
}

func ConfigInstance() interface{} {
	return &netConfig{}
}

// GetConfig :: retrieve and cast connection config from query data
func GetConfig(connection *plugin.Connection) netConfig {
	if connection == nil || connection.GetConfig() == nil {
		return netConfig{}
	}
	config, _ := connection.GetConfig().(netConfig)
	return config
}

func GetConfigTimeout(ctx context.Context, d *plugin.QueryData) time.Duration {
	// default to 2000ms
	ts := 2000
	config := GetConfig(d.Connection)
	if config.Timeout != nil {
		ts = *config.Timeout
	}
	return time.Millisecond * time.Duration(ts)
}

func GetConfigDNSServerAndPort(ctx context.Context, d *plugin.QueryData) string {
	// default to Google
	s := "8.8.8.8:53"
	config := GetConfig(d.Connection)
	if config.DNSServer != nil {
		s = *config.DNSServer
	}
	return s
}
