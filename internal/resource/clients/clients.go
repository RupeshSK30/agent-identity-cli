package clients

import (
	"github.com/ibm-verify/agent-identity-cli/internal/client/oauth2"
	"github.com/ibm-verify/agent-identity-cli/internal/resource"
)

const template = `# Name of the client, shown to the end user.
client_name: My Application
# Whether the client is enabled.
enabled: true
# Grant types the client may use: urn:ietf:params:oauth:grant-type:token-exchange
# or urn:openid:params:grant-type:ciba.
grant_types:
  - urn:ietf:params:oauth:grant-type:token-exchange
  - urn:openid:params:grant-type:ciba
# How the client authenticates at the token endpoint: client_secret_basic,
# client_secret_post, private_key_jwt, tls_client_auth or default.
token_endpoint_auth_method: client_secret_basic
# Scopes the client may request, as a space-delimited string.
scope: openid profile
# Secret of the client. Write-only: the server never returns it. Generated if
# omitted on create, and kept on replace.
# client_secret: change-me
# Free-form labels for grouping and filtering.
tags: [production]
`

// strs converts a list of string-typed enum values for display.
func strs[S ~string](p *[]S) string {
	if p == nil {
		return ""
	}
	s := make([]string, len(*p))
	for i, v := range *p {
		s[i] = string(v)
	}
	return resource.Join(s)
}

// Resource returns the definition of clients, which is all that cmd.NewRoot
// needs. The API has no PATCH, so the patch verb is not offered.
func Resource() *resource.Resource {
	d := &resource.Def[oauth2.Client, oauth2.ClientWriteRequest]{
		Name:     "clients",
		Singular: "client",
		Aliases:  []string{"client"},
		Template: template,
		Columns: []resource.Column[oauth2.Client]{
			{Header: "CLIENT_NAME", Value: func(c *oauth2.Client) string { return resource.Str(c.ClientName) }},
			{Header: "GRANT_TYPES", Value: func(c *oauth2.Client) string { return strs(c.GrantTypes) }},
			{Header: "ENABLED", Value: func(c *oauth2.Client) string { return resource.Bool(c.Enabled) }},
			{Header: "TAGS", Value: func(c *oauth2.Client) string { return strs(c.Tags) }},
		},
		ListFlags: resource.ListSupport{Search: true},

		ID:     func(c *oauth2.Client) string { return resource.Str(c.ClientId) },
		NameOf: func(c *oauth2.Client) string { return resource.Str(c.ClientName) },

		// There is nothing to strip or mask. The server-assigned properties are
		// not in the write model, so input that carries them (the output of
		// get) is accepted and they are dropped when it is read. The read model
		// has no client_secret.

		Get:     get,
		List:    list,
		Create:  create,
		Replace: replace,
		Delete:  remove,
	}
	return d.Resource()
}
