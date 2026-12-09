connection "net" {
  plugin = "net"

  # Timeout in milliseconds for connection attempts.
  # timeout = 2000

  # DNS server and port used for queries. Defaults to using the Google
  # global public server.
  # dns_server = "8.8.8.8:53"

  # Request headers net_http_request adds to requests whose URL is under one
  # of request_headers_url_prefixes. Each value is the name of an environment
  # variable holding the header's value, so a secret such as an API token
  # stays out of queries and config files. A header the query sets itself in
  # request_headers takes precedence.
  # request_headers_from_env = { "Authorization" = "EXAMPLE_API_AUTHORIZATION" }

  # Where the headers above may be sent: same scheme, host and port, and a
  # path at or below the prefix's path. Required with request_headers_from_env.
  # request_headers_url_prefixes = ["https://api.example.com/"]
}
