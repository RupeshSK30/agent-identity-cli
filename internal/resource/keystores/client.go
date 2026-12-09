// Copyright IBM Corp. All Rights Reserved.
//
// SPDX-License-Identifier: Apache-2.0

package keystores

import (
	"context"
	"net/http"
	"net/url"
	"path"

	"github.com/ibm-verify/agent-identity-cli/internal/client/platform"
	"github.com/ibm-verify/agent-identity-cli/internal/resource"
)

// authorize constructs a ClientWithResponses that sends the connection's bearer token.
func authorize(ctx context.Context, c resource.Conn) (*platform.ClientWithResponses, error) {
	d, err := c.Doer()
	if err != nil {
		return nil, err
	}
	return platform.NewClientWithResponses(c.Server, platform.WithHTTPClient(d))
}

// parseError translates a failed response to a CLI resource error.
func parseError(statusCode int, body []byte, apiErr *platform.Error, target string) error {
	return resource.ParseError(statusCode, body, (*resource.APIError)(apiErr), "keystore", target)
}

// get retrieves a keystore by name.
func get(ctx context.Context, c resource.Conn, name string) (*platform.KeystoreSummary, error) {
	client, err := authorize(ctx, c)
	if err != nil {
		return nil, err
	}
	resp, err := client.GetKeystoreWithResponse(ctx, name)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body, resource.FirstError(resp.JSON403, resp.JSON404, resp.JSON500), name)
	}
	return resp.JSON200, nil
}

// list returns keystores. With a search term it walks every page and keeps the
// keystores whose name equals the term; otherwise it asks the server for the
// requested page.
func list(ctx context.Context, c resource.Conn, q resource.ListQuery) ([]*platform.KeystoreSummary, error) {
	client, err := authorize(ctx, c)
	if err != nil {
		return nil, err
	}

	var stores []*platform.KeystoreSummary
	seen := 0
	for page := 1; ; page++ {
		params := &platform.ListKeystoresParams{}
		if q.Search != "" {
			params.Page = &page
		} else {
			if q.Limit > 0 {
				params.Limit = &q.Limit
			}
			if q.Page > 0 {
				params.Page = &q.Page
			}
		}

		resp, err := client.ListKeystoresWithResponse(ctx, params)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
			return nil, parseError(resp.StatusCode(), resp.Body, resource.FirstError(resp.JSON400, resp.JSON403, resp.JSON500), "list")
		}

		var summaries []platform.KeystoreSummary
		if resp.JSON200.Keystores != nil {
			summaries = *resp.JSON200.Keystores
		}
		for _, s := range summaries {
			if q.Search != "" && resource.Str(s.KeystoreName) != q.Search {
				continue
			}
			stores = append(stores, &s)
		}

		seen += len(summaries)
		if q.Search == "" || len(summaries) == 0 {
			break
		}
		if t := resp.JSON200.Total; t != nil && seen >= *t {
			break
		}
	}
	return stores, nil
}

// create registers a new keystore and returns it as stored by the server. The
// API answers with no body, so the keystore is read back.
func create(ctx context.Context, c resource.Conn, v *platform.KeystoreWriteRequest) (*platform.KeystoreSummary, error) {
	client, err := authorize(ctx, c)
	if err != nil {
		return nil, err
	}

	resp, err := client.CreateKeystoreWithResponse(ctx, *v)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated {
		return nil, parseError(resp.StatusCode(), resp.Body, resource.FirstError(resp.JSON400, resp.JSON403, resp.JSON409, resp.JSON415, resp.JSON500), v.KeystoreName)
	}

	// The name is the last segment of Location, falling back to the request name.
	name := v.KeystoreName
	if resp.Headers201 != nil && resp.Headers201.Location != nil {
		if u, err := url.Parse(*resp.Headers201.Location); err == nil {
			if base := path.Base(u.Path); base != "" && base != "." && base != "/" {
				name = base
			}
		}
	}
	if name == "" {
		return &platform.KeystoreSummary{}, nil
	}
	return get(ctx, c, name)
}

// replace fully replaces a keystore and returns it as stored. The API answers
// with no body, so the keystore is read back.
func replace(ctx context.Context, c resource.Conn, name string, v *platform.KeystoreWriteRequest) (*platform.KeystoreSummary, error) {
	client, err := authorize(ctx, c)
	if err != nil {
		return nil, err
	}

	resp, err := client.ReplaceKeystoreWithResponse(ctx, name, *v)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, parseError(resp.StatusCode(), resp.Body, resource.FirstError(resp.JSON400, resp.JSON403, resp.JSON404, resp.JSON415, resp.JSON500), name)
	}
	return get(ctx, c, name)
}

// remove deletes a keystore by name. The API is idempotent: deleting a keystore
// that does not exist succeeds.
func remove(ctx context.Context, c resource.Conn, name string) error {
	client, err := authorize(ctx, c)
	if err != nil {
		return err
	}
	resp, err := client.DeleteKeystoreWithResponse(ctx, name)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body, resource.FirstError(resp.JSON403, resp.JSON500), name)
	}
	return nil
}
