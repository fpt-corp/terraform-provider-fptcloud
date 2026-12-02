package fptcloud_mfke_storage_policy

import (
	"encoding/json"
	"strings"
	common "terraform-provider-fptcloud/commons"
	fptcloud_mfke "terraform-provider-fptcloud/fptcloud/mfke"
)

// MfkeStoragePolicy represents a MFKE storage policy model
type MfkeStoragePolicy struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
	IDDb      string `json:"id_db"`
	Zone      string `json:"zone"`
}

// MfkeStoragePolicyService defines the interface for MFKE storage policy service
type MfkeStoragePolicyService interface {
	ListMfkeStoragePolicy(vpcId string, platform string, useV2 bool) (*[]MfkeStoragePolicy, error)
}

// MfkeStoragePolicyServiceImpl is the implementation of MfkeStoragePolicyService
type MfkeStoragePolicyServiceImpl struct {
	client *common.Client
}

// NewMfkeStoragePolicyService creates a new instance of MFKE storage policy Service with the given client
func NewMfkeStoragePolicyService(client *common.Client) MfkeStoragePolicyService {
	return &MfkeStoragePolicyServiceImpl{client: client}
}

// ListMfkeStoragePolicy get list MFKE storage policy. platform is the VPC
// platform (osp, vmw); useV2 selects the v2 API family, which serves clusters
// that are created through the v2 endpoints. VMW has no m-fke storage-policies
// endpoint and no v2 family, so it always reads the VMware API.
func (s *MfkeStoragePolicyServiceImpl) ListMfkeStoragePolicy(vpcId string, platform string, useV2 bool) (*[]MfkeStoragePolicy, error) {
	platform = strings.ToLower(platform)
	var apiPath = common.ApiPath.ManagedFKEStoragePolicy(vpcId, platform)
	if platform == "vmw" {
		apiPath = common.ApiPath.ManagedFKEStoragePolicyVMW(vpcId)
	} else if useV2 {
		apiPath = common.ApiPath.ManagedFKEStoragePolicyV2(vpcId, platform)
	}
	resp, err := fptcloud_mfke.NewMfkeApiClient(s.client).SendGetWithInfraType(apiPath, platform)
	if err != nil {
		return nil, err
	}

	var storagePolicyResponse struct {
		Data []MfkeStoragePolicy `json:"data"`
	}
	err = json.Unmarshal(resp, &storagePolicyResponse)

	if err != nil {
		return nil, err
	}
	return &storagePolicyResponse.Data, nil
}
