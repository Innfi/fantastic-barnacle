package registry

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

func TestNew(t *testing.T) {
	p, err := New(provider.Config{Name: "mock"}, http.DefaultClient)
	if err != nil || p.Name() != "mock" {
		t.Fatalf("New(mock) = %v, %v", p, err)
	}

	_, err = New(provider.Config{Name: "nope"}, http.DefaultClient)
	if err == nil || !strings.Contains(err.Error(), "available: [mock") {
		t.Fatalf("New(nope) err = %v", err)
	}
}

func TestRegisteredNamesMatchSources(t *testing.T) {
	for _, n := range Names() {
		p, err := New(provider.Config{Name: n}, http.DefaultClient)
		if err != nil {
			t.Errorf("New(%s): %v", n, err)
			continue
		}
		if p.Name() != n {
			t.Errorf("registered as %q but Name() = %q", n, p.Name())
		}
	}
}
