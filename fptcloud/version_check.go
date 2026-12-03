package fptcloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
)

// versionPolicyURL is a var only so tests can point it at a local server.
var versionPolicyURL = "https://raw.githubusercontent.com/fpt-corp/terraform-provider-fptcloud/master/version-policy.json"

const versionPolicyTimeout = 3 * time.Second

type versionPolicy struct {
	MinVersion string `json:"min_version"`
	Message    string `json:"message"`
}

// checkMinVersion warns when this provider is older than version-policy.json asks for; it never fails the run.
func checkMinVersion(ctx context.Context, current string) diag.Diagnostics {
	currentVersion, err := version.NewVersion(current)
	if err != nil {
		return nil
	}

	policy, err := fetchVersionPolicy(ctx)
	if err != nil {
		tflog.Debug(ctx, fmt.Sprintf("skipping the provider version check: %s", err))
		return nil
	}

	minVersion, err := version.NewVersion(policy.MinVersion)
	if err != nil || !currentVersion.LessThan(minVersion) {
		return nil
	}

	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary: fmt.Sprintf("terraform-provider-fptcloud %s is older than the minimum supported version %s",
			currentVersion, minVersion),
		Detail: fmt.Sprintf("%s\n\nSet `version = \">= %s\"` for fptcloud in required_providers, then run `terraform init -upgrade`.",
			policy.Message, minVersion),
	}}
}

func fetchVersionPolicy(ctx context.Context) (*versionPolicy, error) {
	ctx, cancel := context.WithTimeout(ctx, versionPolicyTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, versionPolicyURL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	var policy versionPolicy
	if err := json.NewDecoder(resp.Body).Decode(&policy); err != nil {
		return nil, err
	}
	return &policy, nil
}
