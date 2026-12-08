package serverconnections

import (
	"fmt"

	"github.com/ibm-verify/agent-identity-cli/internal/client/platform"
	"github.com/ibm-verify/agent-identity-cli/internal/resource"
)

const template = `# Name of the server connection. It is the identifier, unique and immutable.
name: my-connection
# Type of the connection: http, ldap or consent_provider. Supply the matching
# block below, and only that one. A consent_provider uses the http block.
type: http
# Configuration for type http.
http:
  # Base URL of the remote service. Required.
  base_url: https://api.example.com
  # Maximum time to wait for one outbound request, in seconds.
  timeout_seconds: 30
  # How the connection authenticates: none, basic, api_key, oauth or mtls.
  authentication:
    type: oauth
    # OAuth token endpoint, client ID and client secret.
    token_url: https://auth.example.com/oauth2/token
    client_id: my-client-id
    client_secret: my-client-secret
    # For type basic use username and password instead.
    # For type api_key use api_key_header and api_key instead.
  # Named operations, keyed by operation name. Path and query values may use
  # {variable} placeholders.
  operations:
    get-user:
      method: GET
      path: /v2/users/{user_id}
      headers:
        Accept: application/json
  # How failed requests are retried: backoff is none, fixed or exponential.
  retry:
    max_attempts: 3
    backoff: exponential

# A connection of type consent_provider uses the http block above, and must
# define exactly the operations assess_consent and store_consents.
# type: consent_provider
# http:
#   base_url: https://consent.example.com
#   operations:
#     assess_consent:
#       method: POST
#       path: /v1/assess
#     store_consents:
#       method: POST
#       path: /v1/consents

# Configuration for type ldap. Use it instead of the http block, and set type
# to ldap.
# ldap:
#   # Host and port of the directory server. Required.
#   host: ldap.example.com
#   port: 636
#   use_ssl: true
#   # The service-account bind DN and password, or references to them.
#   bind_dn: cn=service,dc=example,dc=com
#   bind_password: my-bind-password
#   # Named search templates, keyed by search name. The filter may use
#   # {variable} placeholders. Scope is base, one or subtree.
#   searches:
#     find-user:
#       base_dn: ou=people,dc=example,dc=com
#       filter: (uid={user_id})
#       scope: subtree
#       attributes: [uid, cn, mail]
`

// endpoint returns the base URL of an http connection or host:port of an
// ldap connection.
func endpoint(s *platform.ServerConnection) string {
	switch {
	case s.Http != nil:
		return s.Http.BaseUrl
	case s.Ldap != nil:
		return fmt.Sprintf("%s:%d", s.Ldap.Host, s.Ldap.Port)
	}
	return ""
}

// secrets returns the address of every secret property of the two blocks that
// is set or can be set, so that Strip and Mask cover the same properties. The
// read and the write model share the blocks, so both can use it.
func secrets(h *platform.HTTPConnectionConfig, l *platform.LDAPConnectionConfig) []**string {
	var out []**string
	if h != nil {
		if a := h.Authentication; a != nil {
			out = append(out, &a.ClientSecret, &a.Password, &a.ApiKey)
			if a.TokenTls != nil {
				out = append(out, &a.TokenTls.ClientKey)
			}
		}
		if h.Tls != nil {
			out = append(out, &h.Tls.ClientKey)
		}
	}
	if l != nil {
		out = append(out, &l.BindPassword)
		if l.Tls != nil {
			out = append(out, &l.Tls.ClientKey)
		}
	}
	return out
}

// Resource returns the definition of server connections, which is all that
// cmd.NewRoot needs. The API has no PATCH, so the patch verb is not offered.
func Resource() *resource.Resource {
	d := &resource.Def[platform.ServerConnection, platform.ServerConnectionWriteRequest]{
		Name:     "server-connections",
		Singular: "server-connection",
		Aliases:  []string{"server-connection", "server_connections", "server_connection", "sc"},
		Template: template,
		Columns: []resource.Column[platform.ServerConnection]{
			{Header: "TYPE", Value: func(s *platform.ServerConnection) string { return resource.Str((*string)(&s.Type)) }},
			{Header: "ENDPOINT", Value: endpoint},
		},
		ListFlags: resource.ListSupport{Limit: true, Page: true, Search: true},

		ID:     func(s *platform.ServerConnection) string { return s.Name },
		NameOf: func(s *platform.ServerConnection) string { return s.Name },

		// The timestamps are not in the write model, so input that carries them
		// (the output of get) has them dropped. A secret still holding the mask
		// came from masked output, so it is cleared rather than sent back as
		// the secret.
		Strip: func(s *platform.ServerConnectionWriteRequest) {
			for _, p := range secrets(s.Http, s.Ldap) {
				if *p != nil && **p == resource.Mask {
					*p = nil
				}
			}
		},
		Mask: func(s *platform.ServerConnection) {
			mask := resource.Mask
			for _, p := range secrets(s.Http, s.Ldap) {
				if *p != nil {
					*p = &mask
				}
			}
		},

		Get:     get,
		List:    list,
		Create:  create,
		Replace: replace,
		Delete:  remove,
		Test:    test,
	}
	return d.Resource()
}
