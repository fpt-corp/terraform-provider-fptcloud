package fptcloud

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
)

func servePolicy(t *testing.T, status int, body string) *int32 {
	t.Helper()
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	previous := versionPolicyURL
	versionPolicyURL = server.URL
	t.Cleanup(func() { versionPolicyURL = previous })
	return &calls
}

const policy0378 = `{"min_version": "0.3.78", "message": "Resizing an OSP disk can report a false error."}`

func TestCheckMinVersion_WarnsWhenOlder(t *testing.T) {
	servePolicy(t, http.StatusOK, policy0378)

	diags := checkMinVersion(context.Background(), "0.3.77")

	if len(diags) != 1 || diags[0].Severity != diag.Warning {
		t.Fatalf("want one warning, got %#v", diags)
	}
	if !strings.Contains(diags[0].Summary, "0.3.77") || !strings.Contains(diags[0].Summary, "0.3.78") {
		t.Errorf("summary should name both versions: %q", diags[0].Summary)
	}
	if !strings.Contains(diags[0].Detail, "Resizing an OSP disk") || !strings.Contains(diags[0].Detail, "terraform init -upgrade") {
		t.Errorf("detail should carry the policy message and the upgrade step: %q", diags[0].Detail)
	}
}

func TestCheckMinVersion_SilentWhenEqualOrNewer(t *testing.T) {
	servePolicy(t, http.StatusOK, policy0378)

	for _, current := range []string{"0.3.78", "0.3.92", "1.0.0"} {
		if diags := checkMinVersion(context.Background(), current); len(diags) != 0 {
			t.Errorf("%s: want no diagnostics, got %#v", current, diags)
		}
	}
}

func TestCheckMinVersion_DevBuildDoesNotCallOut(t *testing.T) {
	calls := servePolicy(t, http.StatusOK, policy0378)

	if diags := checkMinVersion(context.Background(), "dev"); len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %#v", diags)
	}
	if atomic.LoadInt32(calls) != 0 {
		t.Errorf("a dev build should not fetch the policy")
	}
}

func TestCheckMinVersion_SilentWhenPolicyUnusable(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
	}{
		"not found":       {http.StatusNotFound, "404: Not Found"},
		"not json":        {http.StatusOK, "<html></html>"},
		"bad min version": {http.StatusOK, `{"min_version": "latest", "message": "x"}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			servePolicy(t, c.status, c.body)
			if diags := checkMinVersion(context.Background(), "0.3.1"); len(diags) != 0 {
				t.Errorf("want no diagnostics, got %#v", diags)
			}
		})
	}
}

func TestCheckMinVersion_GivesUpOnSlowServer(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); server.Close() })
	previous := versionPolicyURL
	versionPolicyURL = server.URL
	t.Cleanup(func() { versionPolicyURL = previous })

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	diags := checkMinVersion(ctx, "0.3.1")

	if len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %#v", diags)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("the check should stop when the context ends, took %s", time.Since(start))
	}
}
