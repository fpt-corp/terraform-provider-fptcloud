package fptcloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
)

// latestVersionURL is a var only so tests can point it at a local server.
var latestVersionURL = "https://registry.terraform.io/v1/providers/fpt-corp/fptcloud"

const (
	latestVersionTimeout = 3 * time.Second
	releaseNotesURL      = "https://github.com/fpt-corp/terraform-provider-fptcloud/releases/tag/v%s"
)

type registryProvider struct {
	Version string `json:"version"`
}

// checkLatestVersion warns when a newer release is on the registry; it never fails the run.
func checkLatestVersion(ctx context.Context, current string) diag.Diagnostics {
	currentVersion, err := version.NewVersion(current)
	if err != nil || versionCheckDisabled() {
		return nil
	}

	latest, err := fetchLatestVersion(ctx)
	if err != nil {
		tflog.Debug(ctx, fmt.Sprintf("skipping the provider version check: %s", err))
		return nil
	}

	latestVersion, err := version.NewVersion(latest)
	if err != nil || !currentVersion.LessThan(latestVersion) {
		return nil
	}

	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary: fmt.Sprintf("terraform-provider-fptcloud %s is not the latest version (%s)",
			currentVersion, latestVersion),
		Detail: fmt.Sprintf("Release notes: %s\n\nSet `version = \">= %s\"` for fptcloud in required_providers, then run `terraform init -upgrade`.",
			fmt.Sprintf(releaseNotesURL, latestVersion), latestVersion),
	}}
}

// versionCheckDisabled follows HashiCorp's CHECKPOINT_DISABLE, except that "false" and "0" keep the check on.
func versionCheckDisabled() bool {
	value := os.Getenv("CHECKPOINT_DISABLE")
	if value == "" {
		return false
	}
	disabled, err := strconv.ParseBool(value)
	return err != nil || disabled
}

func fetchLatestVersion(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, latestVersionTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestVersionURL, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %s", resp.Status)
	}
	var provider registryProvider
	if err := json.NewDecoder(resp.Body).Decode(&provider); err != nil {
		return "", err
	}
	return provider.Version, nil
}
