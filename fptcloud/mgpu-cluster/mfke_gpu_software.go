package fptcloud_mgpu_cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"terraform-provider-fptcloud/commons"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const gpuOperatorKey = "gpu_operator"

type mfkeGpuTarget struct {
	vpcId       string
	clusterName string
	platform    string
	region      string
	tenantId    string
	isV2        bool
}

type mfkeGpuSharing struct {
	clientType string
	maxClient  int64
}

type mfkeGpuDesired struct {
	operatorVersion string
	migStrategy     string
	sharing         map[string]mfkeGpuSharing
}

func (t mfkeGpuTarget) path() string {
	return commons.ApiPath.ManagedKubernetesGpuSoftware(t.vpcId, t.clusterName, t.isV2)
}

func (m *MgpuClusterApiClient) readMfkeGpuSoftware(t mfkeGpuTarget) (*gpuSoftwareReadResponse, map[string]interface{}, error) {
	path := fmt.Sprintf("%s?tenant_id=%s&region=%s", t.path(), url.QueryEscape(t.tenantId), url.QueryEscape(t.region))
	a, err := m.sendGet(path, strings.ToUpper(t.platform))
	if err != nil {
		return nil, nil, err
	}

	var resp gpuSoftwareReadResponse
	if err := json.Unmarshal(a, &resp); err != nil {
		return nil, nil, fmt.Errorf("error unmarshalling gpu-clusters response: %w", err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(a, &raw); err != nil {
		return nil, nil, fmt.Errorf("error unmarshalling gpu-clusters response: %w", err)
	}

	return &resp, raw, nil
}

func (m *MgpuClusterApiClient) activateMfkeGpuSoftware(ctx context.Context, t mfkeGpuTarget) error {
	a, err := m.sendPost(ctx, t.path()+"/activate", strings.ToUpper(t.platform), map[string]string{
		"name":       t.clusterName,
		"infra_type": strings.ToUpper(t.platform),
		"region":     t.region,
		"tenant_id":  t.tenantId,
	})
	if err != nil {
		return err
	}
	return gpuSoftwareResponseError(a)
}

func mfkeGpuWorkers(read []gpuSoftwareWorkerRead, sharing map[string]mfkeGpuSharing) ([]*gpuSoftwareWorkerJson, error) {
	known := map[string]bool{}
	workers := make([]*gpuSoftwareWorkerJson, 0, len(read))
	for _, w := range read {
		known[w.Name] = true
		worker := &gpuSoftwareWorkerJson{
			Name:          w.Name,
			MigProfile:    migProfileForRequest(w.MigProfile),
			MaxClient:     w.MaxClient,
			GpuScheduler:  w.GpuScheduler,
			DriverType:    w.DriverType,
			DriverVersion: w.DriverVersion,
			EnableOperand: w.DeployOperand,
			GpuType:       w.GpuType,
		}
		if worker.GpuScheduler == "" {
			worker.GpuScheduler = gpuValueNone
		}
		if w.MigMode != "" {
			migMode := w.MigMode
			worker.MigMode = &migMode
		}
		clientType := w.SharingClientType
		if s, ok := sharing[w.Name]; ok {
			clientType = s.clientType
			worker.MaxClient = s.maxClient
		}
		if clientType != "" {
			worker.SharingClientType = &clientType
		}
		workers = append(workers, worker)
	}

	for name := range sharing {
		if !known[name] {
			return nil, fmt.Errorf("gpu_sharing names worker group %q, which the GPU software record does not list", name)
		}
	}

	return workers, nil
}

func (m *MgpuClusterApiClient) writeMfkeGpuSoftware(ctx context.Context, t mfkeGpuTarget, desired mfkeGpuDesired) error {
	resp, body, err := m.readMfkeGpuSoftware(t)
	if err != nil && isNotFoundError(err) {
		tflog.Info(ctx, "No GPU software record for cluster "+t.clusterName+", activating")
		if err := m.activateMfkeGpuSoftware(ctx, t); err != nil {
			return fmt.Errorf("error activating GPU software: %w", err)
		}
		resp, body, err = m.readMfkeGpuSoftware(t)
	}
	if err != nil {
		return fmt.Errorf("error reading GPU software: %w", err)
	}

	workers, err := mfkeGpuWorkers(resp.WorkerGroups, desired.sharing)
	if err != nil {
		return err
	}

	operatorVersion := map[string]string{}
	for name, version := range resp.OperatorVersion {
		operatorVersion[name] = version
	}
	operatorVersion[gpuOperatorKey] = desired.operatorVersion

	body["isV2"] = t.isV2
	body["operator_version"] = operatorVersion
	body["worker_groups"] = workers
	if desired.operatorVersion == "" {
		body["mig_strategy"] = nil
	} else {
		body["mig_strategy"] = desired.migStrategy
	}

	a, err := m.sendPut(ctx, t.path(), strings.ToUpper(t.platform), body)
	if err != nil {
		return err
	}
	return gpuSoftwareResponseError(a)
}
