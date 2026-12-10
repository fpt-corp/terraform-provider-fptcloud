package fptcloud_storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"log"
	"strings"
	common "terraform-provider-fptcloud/commons"
	"time"
)

// ResourceStorage function returns a schema.Resource that represents a storage.
// This can be used to create, read, update, and delete operations for a storage in the infrastructure.
func ResourceStorage() *schema.Resource {
	return &schema.Resource{
		Description: "Provides a Fpt cloud storage which can be attached to an instance in order to provide expanded storage.",
		Schema: map[string]*schema.Schema{
			"vpc_id": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The vpc id of the storage",
			},
			"id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The id of the storage",
			},
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.NoZeroValues,
				Description:  "The name of the storage",
			},
			"type": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The type of the storage (EXTERNAL | LOCAL)",
			},
			"size_gb": {
				Type:         schema.TypeInt,
				Required:     true,
				ValidateFunc: validation.IntAtLeast(1),
				Description:  "The size of the storage (in GB)",
			},
			"storage_policy_id": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The policy id of the storage",
			},
			"instance_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The instance attached the storage (require if storage type is local)",
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The created at of the storage",
			},
			"tag_ids": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "List of tag IDs associated with the storage",
			},
		},
		// CreateWithoutTimeout: timeouts.create bounds only the name lookup that
		// follows a timed-out create request. The wait for ENABLED keeps using
		// the provider "timeout", as before, instead of sharing that budget.
		CreateWithoutTimeout: resourceStorageCreate,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(defaultCreateLookupTimeout),
		},
		ReadContext:   resourceStorageRead,
		UpdateContext: resourceStorageUpdate,
		DeleteContext: resourceStorageDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceStorageImport,
		},
	}
}

func resourceStorageImport(_ context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	vpcId, storageId, err := common.ParseVpcImportId(d.Id(), "storage")
	if err != nil {
		return nil, err
	}

	storage, err := NewStorageService(m.(*common.Client)).Get(vpcId, storageId)
	if err != nil {
		if isStorageNotFound(err) {
			return nil, fmt.Errorf("unable to import fptcloud_storage: storage %s was not found in VPC %s; check the VPC id, and that the provider region and tenant_name are the ones the storage lives in", storageId, vpcId)
		}
		return nil, fmt.Errorf("unable to import fptcloud_storage %s from VPC %s: %s", storageId, vpcId, common.DescribeApiError(err))
	}

	switch storage.Type {
	case External:
	case "ROOT":
		return nil, fmt.Errorf("unable to import fptcloud_storage: storage %s is the ROOT disk of instance %s; manage it through that fptcloud_instance (storage_size_gb, storage_policy_id)", storageId, storage.InstanceId)
	default:
		return nil, fmt.Errorf("unable to import fptcloud_storage: only EXTERNAL disks can be imported, storage %s is a %s disk", storageId, storage.Type)
	}
	switch storage.Status {
	case "ENABLED":
	case "DISABLED":
		return nil, fmt.Errorf("unable to import fptcloud_storage: storage %s is DISABLED, the portal no longer finds it in the infrastructure (it may have been deleted)", storageId)
	default:
		return nil, fmt.Errorf("unable to import fptcloud_storage: storage %s is not ENABLED yet (status %q), retry once it is", storageId, storage.Status)
	}

	if err := d.Set("vpc_id", vpcId); err != nil {
		return nil, err
	}
	d.SetId(storageId)
	return []*schema.ResourceData{d}, nil
}

// function to create the new Storage
func resourceStorageCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiClient := m.(*common.Client)
	storageService := NewStorageService(apiClient)

	storageModel := StorageDTO{}
	vpcId, okVpcId := d.GetOk("vpc_id")
	storageType, okStorageType := d.GetOk("type")
	instanceId, okInstanceId := d.GetOk("instance_id")

	if name, ok := d.GetOk("name"); ok {
		storageModel.Name = name.(string)
	}

	if size, ok := d.GetOk("size_gb"); ok {
		storageModel.SizeGb = size.(int)
	}

	if storagePolicyId, ok := d.GetOk("storage_policy_id"); ok {
		storageModel.StoragePolicyId = storagePolicyId.(string)
	}

	if okVpcId {
		storageModel.VpcId = vpcId.(string)
	}

	if okStorageType {
		storageModel.Type = storageType.(string)
	}

	if !(storageModel.Type == Local || storageModel.Type == External) {
		return diag.Errorf("[ERR] Storage type %s not supported", storageModel.Type)
	}

	if okInstanceId {
		instanceIdValue := instanceId.(string)
		storageModel.InstanceId = &instanceIdValue
	}

	if tags, ok := d.GetOk("tag_ids"); ok {
		storageModel.TagIds = expandTagIDs(tags.(*schema.Set))
	}

	if storageType == Local && !okInstanceId {
		return diag.Errorf("[ERR] Instance id is required with storage type LOCAL")
	}

	isExternal := storageModel.Type == External
	wantInstance := ""
	var storageId string
	var err error
	if isExternal {
		// The blocking create endpoint holds the request until the Celery task
		// finishes and regularly times out, so EXTERNAL storages go through the
		// async one. It has no name check, so keep the old duplicate guard here.
		before, nameErr := storageService.LookupStorageByName(storageModel.VpcId, storageModel.Name)
		if nameErr != nil {
			return diag.Errorf("[ERR] Failed to check storage name %s: %s", storageModel.Name, nameErr)
		}
		if before.Found && before.Status == "ENABLED" {
			return diag.Errorf("[ERR] Storage name %s already exists", storageModel.Name)
		}
		if storageModel.InstanceId != nil {
			wantInstance = *storageModel.InstanceId
		}
		storageId, err = storageService.CreateStorageAsync(storageModel)
		if errors.Is(err, ErrCreateRequestTimeout) {
			// The request may have been queued anyway: look for the new
			// storage by name before calling it a failure.
			lookupTimeout := d.Timeout(schema.TimeoutCreate)
			log.Printf("[WARN] %s; looking up storage %s by name for up to %s", err, storageModel.Name, lookupTimeout)
			lookup := func() (StorageNameLookup, error) {
				return storageService.LookupStorageByName(storageModel.VpcId, storageModel.Name)
			}
			storageId, err = waitForNewStorageByName(ctx, lookup, before.Id, lookupTimeout, createLookupInterval)
		}
	} else {
		storageId, err = storageService.CreateStorage(storageModel)
	}
	if err != nil {
		return diag.Errorf("[ERR] Failed to create storage: %s", err)
	}

	d.SetId(storageId)
	setError := d.Set("vpc_id", vpcId.(string))
	if setError != nil {
		return diag.Errorf("[ERR] Failed to create storage")
	}

	attachWatch := newCreateAttachWatch(storageId, wantInstance, func() error {
		_, err := storageService.UpdateAttachedInstance(storageModel.VpcId, storageId, &wantInstance)
		return err
	})

	//Waiting for status active
	createStateConf := &retry.StateChangeConf{
		Pending: []string{"DISABLE", "PENDING", "DISABLED", "CREATING", "ATTACHING"},
		Target:  []string{"ENABLED"},
		Refresh: func() (interface{}, string, error) {
			findStorageModel := FindStorageDTO{
				ID:    storageId,
				VpcId: vpcId.(string),
			}
			resp, err := storageService.FindStorage(findStorageModel)
			if err != nil {
				return 0, "", common.DecodeError(err)
			}
			return resp, attachWatch.state(resp), nil
		},
		Timeout:        time.Duration(apiClient.Timeout) * time.Minute,
		Delay:          createWaitDelay,
		MinTimeout:     createWaitMinTimeout,
		PollInterval:   createWaitPollInterval,
		NotFoundChecks: 120,
	}
	_, err = createStateConf.WaitForStateContext(ctx)
	if err != nil {
		if detail := attachWatch.failureDetail(); detail != "" {
			return diag.Errorf("[Error] Waiting for storage (%s) to be created: %s: %s", d.Id(), detail, err)
		}
		return diag.Errorf("[Error] Waiting for storage (%s) to be created: %s", d.Id(), err)
	}

	// The async endpoint ignores tag_ids; the blocking one applied them itself.
	if isExternal && len(storageModel.TagIds) > 0 {
		if _, err := storageService.UpdateTags(storageModel.VpcId, storageId, storageModel.TagIds); err != nil {
			return diag.Errorf("[ERR] Storage %s was created but applying its tags failed: %s", storageId, err)
		}
	}

	return resourceStorageRead(ctx, d, m)
}

// createWaitState maps a storage to the state the create wait tracks.
//
// Right after the async create the row exists with a null status (measured on
// production: about 10 seconds), which must count as pending, not as an
// unexpected state. The status turns ENABLED on the sync that follows the
// create, and a sync started by another resource can get there before the
// attach is done, so ENABLED only ends the wait once the storage is on the
// requested instance.
func createWaitState(storage *Storage, wantInstance string) string {
	switch {
	case storage.Status == "":
		return "CREATING"
	case storage.Status == "ENABLED" && wantInstance != "" && storage.InstanceId != wantInstance:
		return "ATTACHING"
	default:
		return storage.Status
	}
}

// function to read the Storage
func resourceStorageRead(_ context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiClient := m.(*common.Client)
	storageService := NewStorageService(apiClient)

	log.Printf("[INFO] Retrieving the storage %s", d.Id())

	findStorageModel := FindStorageDTO{}
	findStorageModel.ID = d.Id()

	vpcId, ok := d.GetOk("vpc_id")
	if !ok {
		return diag.Errorf("[ERR] vpc_id is required but not found in state. This may indicate a state corruption issue.")
	}
	vpcIdStr := vpcId.(string)
	if vpcIdStr == "" {
		return diag.Errorf("[ERR] vpc_id is required but is empty in state")
	}
	findStorageModel.VpcId = vpcIdStr

	foundStorage, err := storageService.FindStorage(findStorageModel)
	if err != nil {
		if errors.Is(err, common.TimeoutError) {
			log.Printf("[WARN] Timeout while retrieving storage %s, keeping in state for retry", d.Id())
			return diag.Errorf("[ERR] timeout while retrieving the storage: %s", err)
		}

		var httpErr common.HTTPError
		if errors.As(err, &httpErr) {
			if httpErr.Code == 404 {
				log.Printf("[WARN] Storage %s not found (404), keeping in state for retry", d.Id())
				return diag.Errorf("[ERR] Storage not found (404). Please try again later: %s", err)
			}
			log.Printf("[WARN] HTTP error %d while retrieving storage %s, keeping in state", httpErr.Code, d.Id())
			return diag.Errorf("[ERR] HTTP error while retrieving the storage: %s", err)
		}

		if errors.Is(err, common.ZeroMatchesError) {
			log.Printf("[WARN] Storage %s not found (ZeroMatchesError), keeping in state for retry", d.Id())
			return diag.Errorf("[ERR] Storage not found. Please try again later: %s", err)
		}

		errStr := err.Error()
		if strings.Contains(errStr, "ZeroMatchesError") ||
			(strings.Contains(errStr, "not found") && !strings.Contains(errStr, "timeout")) {
			log.Printf("[WARN] Storage %s not found (%s), keeping in state for retry", d.Id(), errStr)
			return diag.Errorf("[ERR] Storage not found. Please try again later: %s", err)
		}

		log.Printf("[WARN] Error retrieving storage %s: %s. Keeping in state for retry.", d.Id(), err)
		return diag.Errorf("[ERR] failed retrieving the storage: %s", err)
	}

	if foundStorage == nil {
		log.Printf("[WARN] FindStorage returned nil for storage %s, but no error. Keeping in state for retry.", d.Id())
		return diag.Errorf("[ERR] Storage API returned empty response. Please try again later: storage %s", d.Id())
	}

	expectedId := d.Id()
	if foundStorage.ID == "" {
		log.Printf("[WARN] Storage %s returned empty ID, keeping in state for retry", expectedId)
		return diag.Errorf("[ERR] Storage returned empty ID. Please try again later: storage %s", d.Id())
	}

	if foundStorage.ID != expectedId {
		log.Printf("[ERR] Storage ID mismatch: expected %s, got %s. This may indicate API query issue.", expectedId, foundStorage.ID)
		return diag.Errorf("[ERR] storage ID mismatch: expected %s but API returned %s. This may indicate a query parameter issue.", expectedId, foundStorage.ID)
	}

	if foundStorage.Status != "ENABLED" {
		log.Printf("[WARN] Storage %s status is %s (not ENABLED), keeping in state", d.Id(), foundStorage.Status)
	}

	d.SetId(foundStorage.ID)

	if err := d.Set("name", foundStorage.Name); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("size_gb", foundStorage.SizeGb); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("storage_policy_id", foundStorage.StoragePolicyId); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("type", foundStorage.Type); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("instance_id", foundStorage.InstanceId); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("vpc_id", foundStorage.VpcId); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("created_at", foundStorage.CreatedAt); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("tag_ids", foundStorage.TagIds); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

// function to update the Storage
func resourceStorageUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiClient := m.(*common.Client)
	storageService := NewStorageService(apiClient)

	if d.HasChange("type") {
		return diag.Errorf("[ERR] Storage type can not be changed")
	}

	updateStorageModel := UpdateStorageDTO{}

	vpcId := d.Get("vpc_id").(string)
	hasChangedSize := d.HasChange("size_gb")
	hasChangedStoragePolicy := d.HasChange("storage_policy_id")
	hasChangedName := d.HasChange("name")
	hasChangeAttachedInstance := d.HasChange("instance_id")
	hasChangeTags := d.HasChange("tag_ids")

	if hasChangedSize || hasChangedName || hasChangedStoragePolicy {
		useResizeEndpoint := false
		if d.Get("type").(string) == External {
			platform, err := GetVpcPlatform(ctx, apiClient, vpcId)
			if err != nil {
				tflog.Warn(ctx, fmt.Sprintf(
					"could not read the platform of vpc %s (%s), using the legacy update endpoint", vpcId, err))
			} else {
				useResizeEndpoint = platform == PlatformOsp
				tflog.Info(ctx, fmt.Sprintf("vpc %s runs on %s", vpcId, platform))
			}
		}

		if useResizeEndpoint {
			wantGb := d.Get("size_gb").(int)
			_, err := storageService.ResizeStorage(vpcId, ResizeStorageDTO{
				DiskId:          d.Id(),
				Size:            wantGb,
				Name:            d.Get("name").(string),
				StoragePolicyId: d.Get("storage_policy_id").(string),
			})
			if err != nil {
				return diag.Errorf("[ERR] An error occurred while resizing storage %s: %s", d.Id(), err)
			}
			resizeTimeout := time.Duration(apiClient.Timeout) * time.Minute
			if err := waitForResize(ctx, storageService, vpcId, d.Id(), wantGb, resizeTimeout); err != nil {
				return diag.FromErr(err)
			}
		} else {
			updateStorageModel.Name = d.Get("name").(string)
			updateStorageModel.SizeGb = d.Get("size_gb").(int)
			updateStorageModel.StoragePolicyId = d.Get("storage_policy_id").(string)
			_, err := storageService.UpdateStorage(vpcId, d.Id(), updateStorageModel)
			if err != nil {
				return diag.Errorf("[ERR] An error occurred while update storage %s", err)
			}
		}
	}

	if hasChangeAttachedInstance {
		instanceId := d.Get("instance_id")
		storageType := d.Get("type")
		if storageType == Local {
			return diag.Errorf("[ERR] Can not update attached when storage type is LOCAL")
		}

		var instanceIdStr *string
		if instanceId != nil {
			if id, ok := instanceId.(string); ok && id != "" {
				instanceIdStr = &id
			}
		}

		_, err := storageService.UpdateAttachedInstance(vpcId, d.Id(), instanceIdStr)
		if err != nil {
			return diag.Errorf("[ERR] An error occurred while change attached instance from storage %s: %s", d.Id(), err)
		}
	}

	if hasChangeTags {
		tagIds := expandTagIDs(d.Get("tag_ids").(*schema.Set))
		_, err := storageService.UpdateTags(vpcId, d.Id(), tagIds)
		if err != nil {
			return diag.Errorf("[ERR] An error occurred while updating storage tags %s", err)
		}
	}

	//Waiting for status active
	createStateConf := &retry.StateChangeConf{
		Pending: []string{"DISABLE", "DISABLED", "PENDING", "UPDATING", "ATTACHING"},
		Target:  []string{"ENABLED"},
		Refresh: func() (interface{}, string, error) {
			findStorageModel := FindStorageDTO{
				ID:    d.Id(),
				VpcId: vpcId,
			}
			resp, err := storageService.FindStorage(findStorageModel)
			if err != nil {
				return 0, "", common.DecodeError(err)
			}
			return resp, resp.Status, nil
		},
		Timeout:        time.Duration(apiClient.Timeout) * time.Minute,
		Delay:          3 * time.Second,
		MinTimeout:     3 * time.Second,
		NotFoundChecks: 120,
	}
	_, err := createStateConf.WaitForStateContext(ctx)
	if err != nil {
		return diag.Errorf("[Error] Waiting for storage (%s) to be updated: %s", d.Id(), err)
	}
	return resourceStorageRead(ctx, d, m)
}

// function to delete the Storage
func resourceStorageDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiClient := m.(*common.Client)
	storageService := NewStorageService(apiClient)

	log.Printf("[INFO] Deleting the volume %s", d.Id())

	vpcId, okVpcId := d.GetOk("vpc_id")

	if !okVpcId {
		return diag.Errorf("[ERR] Vpc id is required")
	}

	var platform string
	var err error
	if d.Get("type").(string) == External {
		platform, err = GetVpcPlatform(ctx, apiClient, vpcId.(string))
	}
	if err != nil {
		tflog.Warn(ctx, fmt.Sprintf(
			"could not read the platform of vpc %s (%s), using the legacy delete endpoint", vpcId, err))
	} else if platform == PlatformOsp {
		if err := deleteStorageQueued(ctx, storageService, vpcId.(string), d.Id(), queuedDeleteTimeout); err != nil {
			return diag.Errorf("[ERR] An error occurred while trying to delete the storage %s: %s", d.Id(), err)
		}
		return nil
	}

	_, err = storageService.DeleteStorage(vpcId.(string), d.Id())

	if err != nil {
		return diag.Errorf("[ERR] An error occurred while trying to delete the storage %s", err)
	}
	return nil
}

func expandTagIDs(tagSet *schema.Set) []string {
	tagIds := make([]string, 0, tagSet.Len())
	for _, tag := range tagSet.List() {
		tagIds = append(tagIds, tag.(string))
	}
	return tagIds
}

const defaultCreateLookupTimeout = 15 * time.Minute

// createLookupInterval is a var only so tests can poll faster.
var createLookupInterval = 10 * time.Second

// waitForNewStorageByName polls the name lookup until a storage row other than
// previousId carries the name, and returns its id. previousId is the row seen
// before the create request: deleted storages keep a DISABLED row with their
// name, so the name alone does not prove the create went through. The new row
// is accepted in any status; a concurrent sync can already have marked it
// DISABLED, and the caller waits for ENABLED afterwards. Lookup errors are
// retried until the timeout, since the API that just timed out may still be
// struggling.
func waitForNewStorageByName(ctx context.Context, lookup func() (StorageNameLookup, error), previousId string, timeout time.Duration, interval time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		found, err := lookup()
		if err != nil {
			lastErr = err
			log.Printf("[WARN] Looking up the storage by name failed, retrying: %s", err)
		} else if found.Found && found.Id != previousId {
			return found.Id, nil
		}

		if time.Now().Add(interval).After(deadline) {
			if lastErr != nil {
				return "", fmt.Errorf("create request timed out and no new storage appeared under its name within %s (last lookup error: %s)", timeout, lastErr)
			}
			return "", fmt.Errorf("create request timed out and no new storage appeared under its name within %s", timeout)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(interval):
		}
	}
}

func waitForResize(ctx context.Context, service StorageService, vpcId string, storageId string, wantGb int, timeout time.Duration) error {
	conf := &retry.StateChangeConf{
		Pending: []string{"resizing"},
		Target:  []string{"resized"},
		Refresh: func() (interface{}, string, error) {
			found, err := service.FindStorage(FindStorageDTO{ID: storageId, VpcId: vpcId})
			if err != nil {
				return 0, "", common.DecodeError(err)
			}
			if found.SizeGb == wantGb {
				return found, "resized", nil
			}
			return found, "resizing", nil
		},
		Timeout:    timeout,
		Delay:      3 * time.Second,
		MinTimeout: 3 * time.Second,
	}

	if _, err := conf.WaitForStateContext(ctx); err != nil {
		return fmt.Errorf(
			"[ERR] storage %s was still not %d GB %s after the API accepted the resize: %s",
			storageId, wantGb, timeout, err)
	}
	return nil
}
