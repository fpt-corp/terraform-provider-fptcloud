package fptcloud_storage_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	test_helper "terraform-provider-fptcloud/commons/test-helper"
	fptcloud_storage "terraform-provider-fptcloud/fptcloud/storage"
)

// These run terraform apply, plan and destroy against FakeAttachBackend, so
// they need the terraform binary but no credentials.

// requireTerraform skips the test when no terraform binary is available. The
// SDK would download one, but the release signing key in its hc-install has
// expired, so the download always fails.
func requireTerraform(t *testing.T) {
	t.Helper()
	if os.Getenv("TF_ACC_TERRAFORM_PATH") != "" {
		return
	}
	if _, err := exec.LookPath("terraform"); err != nil {
		t.Skip("terraform is not on PATH: install it or set TF_ACC_TERRAFORM_PATH to run this test")
	}
}

func storageConfig(apiURL, instanceId string) string {
	instanceLine := ""
	if instanceId != "" {
		instanceLine = fmt.Sprintf("instance_id       = %q", instanceId)
	}
	return fmt.Sprintf(`
provider "fptcloud" {
  token        = "test-token"
  tenant_name  = "test-tenant"
  region       = "VN/HAN"
  api_endpoint = %q
}

resource "fptcloud_storage" "data" {
  vpc_id            = %q
  name              = "data-01"
  type              = "EXTERNAL"
  size_gb           = 10
  storage_policy_id = "policy-db"
  %s
}
`, apiURL, fptcloud_storage.FakeVpcId, instanceLine)
}

func runStorageE2E(t *testing.T, api *fptcloud_storage.FakeAttachBackend, instanceId string, wantAttachCalls int) {
	requireTerraform(t)
	server := httptest.NewServer(http.HandlerFunc(api.Handler))
	t.Cleanup(server.Close)

	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: test_helper.TestProviderFactories,
		Steps: []resource.TestStep{{
			Config: storageConfig(server.URL, instanceId),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("fptcloud_storage.data", "id", fptcloud_storage.FakeStorageId),
				resource.TestCheckResourceAttr("fptcloud_storage.data", "instance_id", instanceId),
				func(*terraform.State) error {
					if got := api.CreateVmIdArg(); got != instanceId {
						return fmt.Errorf("create request vm_id = %v, want %q", got, instanceId)
					}
					if got := len(api.UpdateAttachedBodies()); got != wantAttachCalls {
						return fmt.Errorf("update-attached called %d times, want %d", got, wantAttachCalls)
					}
					return nil
				},
			),
		}},
		CheckDestroy: func(*terraform.State) error {
			if got := api.DeleteCalls(); got != 1 {
				return fmt.Errorf("storage deleted %d times, want 1", got)
			}
			return nil
		},
	})
}

// The storage is not attached by the create: apply still ends with the storage
// on the instance, a plan right after it is empty, and destroy deletes it.
func TestE2EStorageCreate_AttachedByTheProvider(t *testing.T) {
	fptcloud_storage.SetFastCreateWait(t, 50*time.Millisecond)
	runStorageE2E(t, &fptcloud_storage.FakeAttachBackend{NullPolls: 3, SkipAttach: true}, fptcloud_storage.FakeInstance, 1)
}

// The create attaches the storage itself: the provider sends no attach.
func TestE2EStorageCreate_AttachedByTheCreate(t *testing.T) {
	fptcloud_storage.SetFastCreateWait(t, time.Hour)
	runStorageE2E(t, &fptcloud_storage.FakeAttachBackend{NullPolls: 3, AttachAfterPolls: 4}, fptcloud_storage.FakeInstance, 0)
}

// A storage created without instance_id is never attached, even once the grace period is over.
func TestE2EStorageCreate_WithoutInstance(t *testing.T) {
	fptcloud_storage.SetFastCreateWait(t, time.Millisecond)
	runStorageE2E(t, &fptcloud_storage.FakeAttachBackend{NullPolls: 3}, "", 0)
}
