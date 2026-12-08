package keystores

import (
	"strconv"

	"github.com/ibm-verify/agent-identity-cli/internal/client/platform"
	"github.com/ibm-verify/agent-identity-cli/internal/resource"
)

const template = `# Unique name of the keystore. Identifier, immutable. Required.
# Other resources refer to it as "ks:<name>".
keystore_name: my-keystore
# Type of the keystore: p12 or pem. Required.
keystore_type: p12
# Content of the keystore. Write-only, never returned.
# For p12, the base64-encoded PKCS#12 file.
# For pem, a JSON document such as
# {"certificates":[{"label":"ca","content":"-----BEGIN CERTIFICATE-----..."}],
#  "keys":[{"label":"signing","content":"-----BEGIN PRIVATE KEY-----..."}]}
keystore_data: MIIJqQIBAzCCCW8GCSqGSIb3DQEHAaCCCWAEgglc...
# Password of a p12 keystore. Write-only, never returned.
keystore_password: changeit
`

// timestamp formats a millisecond Unix timestamp for a table cell.
func timestamp(t *int64) string {
	if t == nil {
		return ""
	}
	return strconv.FormatInt(*t, 10)
}

// Resource returns the definition of keystores, which is all that cmd.NewRoot
// needs. The API has no PATCH, so the patch verb is not offered.
func Resource() *resource.Resource {
	d := &resource.Def[platform.KeystoreSummary, platform.KeystoreWriteRequest]{
		Name:     "keystores",
		Singular: "keystore",
		Aliases:  []string{"keystore", "key-stores", "key-store"},
		Template: template,
		Columns: []resource.Column[platform.KeystoreSummary]{
			{Header: "TYPE", Value: func(k *platform.KeystoreSummary) string { return resource.Str(k.KeystoreType) }},
			{Header: "UPDATED_AT", Value: func(k *platform.KeystoreSummary) string { return timestamp(k.UpdatedAt) }},
		},
		ListFlags: resource.ListSupport{Limit: true, Page: true, Search: true},

		ID:     func(k *platform.KeystoreSummary) string { return resource.Str(k.KeystoreName) },
		NameOf: func(k *platform.KeystoreSummary) string { return resource.Str(k.KeystoreName) },

		// Nothing to strip or mask. The timestamps are not in the write model,
		// so input that carries them (the output of get) has them dropped, and
		// the data and password are never returned.

		Get:     get,
		List:    list,
		Create:  create,
		Replace: replace,
		Delete:  remove,
	}
	return d.Resource()
}
