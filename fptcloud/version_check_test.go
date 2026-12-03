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

func serveRegistry(t *testing.T, status int, body string) *int32 {
	t.Helper()
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	previous := latestVersionURL
	latestVersionURL = server.URL
	t.Cleanup(func() { latestVersionURL = previous })
	return &calls
}

const registryLatest0392 = `{"id": "fpt-corp/fptcloud/0.3.92", "version": "0.3.92", "tag": "v0.3.92"}`

func TestCheckLatestVersion_WarnsWhenOlder(t *testing.T) {
	serveRegistry(t, http.StatusOK, registryLatest0392)

	diags := checkLatestVersion(context.Background(), "0.3.77")

	if len(diags) != 1 || diags[0].Severity != diag.Warning {
		t.Fatalf("want one warning, got %#v", diags)
	}
	if !strings.Contains(diags[0].Summary, "0.3.77") || !strings.Contains(diags[0].Summary, "0.3.92") {
		t.Errorf("summary should name both versions: %q", diags[0].Summary)
	}
	if !strings.Contains(diags[0].Detail, "/releases/tag/v0.3.92") || !strings.Contains(diags[0].Detail, "terraform init -upgrade") {
		t.Errorf("detail should link the release notes and give the upgrade step: %q", diags[0].Detail)
	}
}

func TestCheckLatestVersion_SilentWhenLatestOrNewer(t *testing.T) {
	serveRegistry(t, http.StatusOK, registryLatest0392)

	for _, current := range []string{"0.3.92", "0.3.93"} {
		if diags := checkLatestVersion(context.Background(), current); len(diags) != 0 {
			t.Errorf("%s: want no diagnostics, got %#v", current, diags)
		}
	}
}

func TestCheckLatestVersion_DevBuildDoesNotCallOut(t *testing.T) {
	calls := serveRegistry(t, http.StatusOK, registryLatest0392)

	if diags := checkLatestVersion(context.Background(), "dev"); len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %#v", diags)
	}
	if atomic.LoadInt32(calls) != 0 {
		t.Errorf("a dev build should not call the registry")
	}
}

func TestCheckLatestVersion_CheckpointDisable(t *testing.T) {
	cases := map[string]bool{
		"":      true,
		"false": true,
		"0":     true,
		"true":  false,
		"1":     false,
		"yes":   false,
	}
	for value, wantCheck := range cases {
		t.Run("CHECKPOINT_DISABLE="+value, func(t *testing.T) {
			calls := serveRegistry(t, http.StatusOK, registryLatest0392)
			t.Setenv("CHECKPOINT_DISABLE", value)

			diags := checkLatestVersion(context.Background(), "0.3.77")

			if gotCheck := atomic.LoadInt32(calls) == 1 && len(diags) == 1; gotCheck != wantCheck {
				t.Errorf("want check=%v, got %d registry call(s) and %d diagnostic(s)", wantCheck, atomic.LoadInt32(calls), len(diags))
			}
		})
	}
}

func TestCheckLatestVersion_SilentWhenRegistryUnusable(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
	}{
		"not found":   {http.StatusNotFound, `{"errors":["Not Found"]}`},
		"not json":    {http.StatusOK, "<html></html>"},
		"no version":  {http.StatusOK, `{"id": "fpt-corp/fptcloud"}`},
		"bad version": {http.StatusOK, `{"version": "latest"}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			serveRegistry(t, c.status, c.body)
			if diags := checkLatestVersion(context.Background(), "0.3.1"); len(diags) != 0 {
				t.Errorf("want no diagnostics, got %#v", diags)
			}
		})
	}
}

func TestCheckLatestVersion_GivesUpOnSlowServer(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); server.Close() })
	previous := latestVersionURL
	latestVersionURL = server.URL
	t.Cleanup(func() { latestVersionURL = previous })

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	diags := checkLatestVersion(ctx, "0.3.1")

	if len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %#v", diags)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("the check should stop when the context ends, took %s", time.Since(start))
	}
}
