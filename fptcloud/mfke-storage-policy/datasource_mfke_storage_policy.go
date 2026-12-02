package fptcloud_mfke_storage_policy

import (
	"context"
	"fmt"
	"strings"
	common "terraform-provider-fptcloud/commons"
	data_list "terraform-provider-fptcloud/commons/data-list"
	fptcloud_dfke "terraform-provider-fptcloud/fptcloud/dfke"
	fptcloud_mfke "terraform-provider-fptcloud/fptcloud/mfke"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// DataSourceMfkeStoragePolicy function returns a schema.Resource that represents MFKE storage policies.
// This can be used to query and retrieve details about MFKE storage policies in the infrastructure.
func DataSourceMfkeStoragePolicy() *schema.Resource {
	dataListConfig := &data_list.ResourceConfig{
		Description:         "Retrieves information about the MFKE storage policies that fpt cloud supports, with the ability to filter the results.",
		RecordSchema:        mfkeStoragePolicySchema(),
		ResultAttributeName: "storage_policies",
		FlattenRecord:       flattenMfkeStoragePolicy,
		GetRecords:          getMfkeStoragePolicies,
		ExtraQuerySchema: map[string]*schema.Schema{
			"vpc_id": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.NoZeroValues,
				Description:  "The vpc id of the MFKE storage policy",
			},
			"k8s_version": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The Kubernetes version of the cluster the storage policy is for, e.g. `1.33.5`. Clusters from version 1.33 on the OSP platform use the v2 API, which has its own storage policies. When omitted, the v1 storage policies are returned.",
			},
		},
	}

	return data_list.NewResource(dataListConfig)
}

func mfkeStoragePolicySchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"id": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The id of the storage policy",
		},
		"name": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The name of the storage policy",
		},
		"is_default": {
			Type:        schema.TypeBool,
			Computed:    true,
			Description: "Whether this is the default storage policy",
		},
		"id_db": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The database id of the storage policy",
		},
		"zone": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The zone of the storage policy. Empty on the VMW platform, whose API does not return a zone.",
		},
	}
}

func flattenMfkeStoragePolicy(storagePolicy, _ interface{}, _ map[string]interface{}) (map[string]interface{}, error) {
	s := storagePolicy.(MfkeStoragePolicy)

	flattened := map[string]interface{}{}
	flattened["id"] = s.ID
	flattened["name"] = s.Name
	flattened["is_default"] = s.IsDefault
	flattened["id_db"] = s.IDDb
	flattened["zone"] = s.Zone

	return flattened, nil
}

func getMfkeStoragePolicies(m interface{}, extra map[string]interface{}) ([]interface{}, error) {
	apiClient := m.(*common.Client)
	storageService := NewMfkeStoragePolicyService(apiClient)

	vpcId, ok := extra["vpc_id"].(string)
	if !ok {
		return nil, fmt.Errorf("[ERR] vpc id is required")
	}

	platform, err := fptcloud_dfke.NewTenancyApiClient(apiClient).GetVpcPlatform(context.Background(), vpcId)
	if err != nil {
		return nil, fmt.Errorf("[ERR] Failed to get platform of vpc %s: %s", vpcId, err)
	}

	k8sVersion, _ := extra["k8s_version"].(string)
	useV2 := fptcloud_mfke.RequiresV2API(platform, strings.TrimPrefix(k8sVersion, "v"))

	storagePolicies, err := storageService.ListMfkeStoragePolicy(vpcId, platform, useV2)
	if err != nil {
		return nil, fmt.Errorf("[ERR] Failed to retrieve MFKE storage policy: %s", err)
	}

	var templates []interface{}
	for _, storagePolicy := range *storagePolicies {
		templates = append(templates, storagePolicy)
	}

	return templates, nil
}
