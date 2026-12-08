package resource

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/ibm-verify/agent-identity-cli/internal/input"
)

type thing struct {
	ID   *string `json:"id,omitempty" yaml:"id,omitempty"`
	Name *string `json:"name,omitempty" yaml:"name,omitempty"`
}

func ptr(s string) *string { return &s }

// fake is a definition whose list returns whatever the test sets.
func fake(items ...*thing) *Resource {
	d := &Def[thing, thing]{
		Name: "things", Singular: "thing",
		Template: "name: x\n",
		ID:       func(v *thing) string { return Str(v.ID) },
		NameOf:   func(v *thing) string { return Str(v.Name) },
		Get:      func(context.Context, Conn, string) (*thing, error) { return items[0], nil },
		List:     func(context.Context, Conn, ListQuery) ([]*thing, error) { return items, nil },
	}
	return d.Resource()
}

func TestFindMatchesTheNameExactly(t *testing.T) {
	r := fake(
		&thing{ID: ptr("1"), Name: ptr("web")},
		&thing{ID: ptr("2"), Name: ptr("web-2")}, // the server's search is a substring match
	)
	id, err := r.Find(t.Context(), Conn{}, "web")
	if err != nil || id != "1" {
		t.Errorf("id=%q err=%v", id, err)
	}
	if _, err := r.Find(t.Context(), Conn{}, "we"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a prefix is not a match: %v", err)
	}
}

func TestFindRefusesToPickOne(t *testing.T) {
	r := fake(&thing{ID: ptr("1"), Name: ptr("dup")}, &thing{ID: ptr("2"), Name: ptr("dup")})
	_, err := r.Find(t.Context(), Conn{}, "dup")
	if !errors.Is(err, ErrAmbiguousName) || !strings.Contains(err.Error(), "1, 2") {
		t.Errorf("want an ambiguity error listing both ids, got %v", err)
	}
}

func TestOptionalVerbsAreNilWhenTheDefinitionHasNone(t *testing.T) {
	r := fake(&thing{ID: ptr("1"), Name: ptr("a")})
	if r.Create != nil || r.Replace != nil || r.Patch != nil || r.Delete != nil {
		t.Errorf("a verb without a function must not be offered: %+v", r)
	}
	if r.Get == nil || r.List == nil || r.Find == nil {
		t.Error("get, list and find are always offered")
	}
}

func TestListingTable(t *testing.T) {
	r := fake(&thing{ID: ptr("1"), Name: ptr("a")}, &thing{ID: ptr("2")})
	l, err := r.List(t.Context(), Conn{}, ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := l.WriteTable(&b); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 3 || strings.Fields(lines[0])[1] != "NAME" || strings.Fields(lines[2])[1] != "-" {
		t.Errorf("table: %q", b.String())
	}
}

func TestParseKeepsIDOnlyForTheCheck(t *testing.T) {
	r := fake(&thing{})
	p, err := r.Parse(&input.Data{Bytes: []byte("name: n\n")})
	if err != nil || p.Empty() {
		t.Fatalf("%v empty=%v", err, p.Empty())
	}
	if _, err := r.Parse(&input.Data{Bytes: []byte("[1]")}); !errors.Is(err, input.ErrInvalidInput) {
		t.Errorf("a list: %v", err)
	}
}

func TestFirstError(t *testing.T) {
	type payload struct{ n int }
	a, b := &payload{1}, &payload{2}
	if FirstError(nil, a, b) != a || FirstError[payload](nil, nil) != nil || FirstError[payload]() != nil {
		t.Error("FirstError should return the first non-nil payload")
	}
}

func TestParseError(t *testing.T) {
	desc := "No such thing"
	empty := ""
	for _, tc := range []struct {
		name   string
		status int
		body   string
		api    *APIError
		target error
		text   string
	}{
		{"401", http.StatusUnauthorized, "", nil, ErrUnauthorized, ""},
		{"404", http.StatusNotFound, `{"error":"x"}`, &APIError{Error: "x"}, ErrNotFound, `no thing "t" was found`},
		{"payload with description", http.StatusBadRequest, "", &APIError{Error: "invalid_request", ErrorDescription: &desc}, nil, "invalid_request: No such thing"},
		{"payload with empty description", http.StatusBadRequest, "", &APIError{Error: "invalid_request", ErrorDescription: &empty}, nil, "invalid_request"},
		{"payload without code, body is used", http.StatusBadRequest, `{"error":"from_body","error_description":"d"}`, &APIError{}, nil, "server returned status code 400"},
		{"no payload, body is parsed", http.StatusConflict, `{"error":"conflict","error_description":"exists"}`, nil, nil, "conflict: exists"},
		{"no payload, body is not an error", http.StatusInternalServerError, "boom", nil, nil, "server returned status code 500: boom"},
		{"nothing at all", http.StatusInternalServerError, "", nil, nil, "server returned status code 500"},
	} {
		err := ParseError(tc.status, []byte(tc.body), tc.api, "thing", "t")
		if err == nil {
			t.Errorf("%s: no error", tc.name)
			continue
		}
		if tc.target != nil && !errors.Is(err, tc.target) {
			t.Errorf("%s: want %v, got %v", tc.name, tc.target, err)
		}
		if tc.text != "" && !strings.Contains(err.Error(), tc.text) {
			t.Errorf("%s: %q should contain %q", tc.name, err, tc.text)
		}
	}
}

// A singleton has no ID, name or list, so the definition needs none of them,
// and the resource offers neither list nor find.
func TestSingletonNeedsNoIDNameOrList(t *testing.T) {
	d := &Def[thing, thing]{
		Name: "things", Singular: "thing", Singleton: true,
		Template: "name: x\n",
		Get:      func(context.Context, Conn, string) (*thing, error) { return &thing{Name: ptr("only")}, nil },
		Replace: func(_ context.Context, _ Conn, id string, v *thing) (*thing, error) {
			if id != "" {
				t.Errorf("a singleton is addressed with no id, got %q", id)
			}
			return v, nil
		},
	}
	r := d.Resource()
	if !r.Singleton || r.List != nil || r.Find != nil {
		t.Errorf("a singleton has no list or find: %+v", r)
	}

	obj, err := r.Get(t.Context(), Conn{}, "")
	if err != nil || obj.ID != "" || obj.Name != "" {
		t.Errorf("get: %+v %v", obj, err)
	}

	// An "id" in the data is no clash: there is nothing for it to name.
	p, err := r.Parse(&input.Data{Bytes: []byte("id: other\nname: n\n")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Replace(t.Context(), Conn{}, "", p); err != nil {
		t.Errorf("replace: %v", err)
	}
}

func TestNotSetIsNotFound(t *testing.T) {
	err := NotSet("thing")
	if !errors.Is(err, ErrNotFound) || err.Error() != "the thing has not been set" {
		t.Errorf("err: %v", err)
	}
}

// gadget is a read model with properties that the write model lacks.
type gadget struct {
	ID      *string `json:"id,omitempty" yaml:"id,omitempty"`
	Name    *string `json:"name,omitempty" yaml:"name,omitempty"`
	Created *string `json:"created_at,omitempty" yaml:"created_at,omitempty"`
}

// gadgetWrite has no id and no created_at, and one property that is never read.
type gadgetWrite struct {
	Name   *string `json:"name,omitempty" yaml:"name,omitempty"`
	Secret *string `json:"secret,omitempty" yaml:"secret,omitempty"`
}

func gadgets(sent **gadgetWrite) *Resource {
	d := &Def[gadget, gadgetWrite]{
		Name: "gadgets", Singular: "gadget",
		Template: "name: x\n",
		ID:       func(v *gadget) string { return Str(v.ID) },
		NameOf:   func(v *gadget) string { return Str(v.Name) },
		Get:      func(context.Context, Conn, string) (*gadget, error) { return &gadget{}, nil },
		Replace: func(_ context.Context, _ Conn, _ string, v *gadgetWrite) (*gadget, error) {
			*sent = v
			return &gadget{ID: ptr("1"), Name: v.Name}, nil
		},
	}
	return d.Resource()
}

func TestParseDecodesIntoTheWriteModel(t *testing.T) {
	var sent *gadgetWrite
	r := gadgets(&sent)
	p, err := r.Parse(&input.Data{Bytes: []byte("id: 1\ncreated_at: now\nname: n\nsecret: s\n")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Replace(t.Context(), Conn{}, "1", p); err != nil {
		t.Fatal(err)
	}
	if sent == nil || Str(sent.Name) != "n" || Str(sent.Secret) != "s" {
		t.Errorf("the write model should carry name and secret: %+v", sent)
	}
}

func TestEmptyIsComputedOnTheWriteModel(t *testing.T) {
	var sent *gadgetWrite
	r := gadgets(&sent)
	p, err := r.Parse(&input.Data{Bytes: []byte("id: 1\ncreated_at: now\n")})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Empty() {
		t.Error("read-only properties only: nothing is left to send")
	}
}

func TestIDCheckWorksWhenTheWriteModelHasNoID(t *testing.T) {
	var sent *gadgetWrite
	r := gadgets(&sent)
	p, err := r.Parse(&input.Data{Bytes: []byte("id: other\nname: n\n")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Replace(t.Context(), Conn{}, "1", p); !errors.Is(err, input.ErrInvalidInput) {
		t.Errorf("a payload naming another object must be refused: %v", err)
	}
	if sent != nil {
		t.Error("nothing may be sent")
	}
	if _, err := r.Replace(t.Context(), Conn{}, "other", p); err != nil {
		t.Errorf("the same id is accepted: %v", err)
	}
}
