package fptcloud

import (
	"context"
	"log"
	common "terraform-provider-fptcloud/commons"
	fptcloud_alert "terraform-provider-fptcloud/fptcloud/alert"
	fptcloud_backup_native "terraform-provider-fptcloud/fptcloud/backup_native"
	fptcloud_backup_veeam "terraform-provider-fptcloud/fptcloud/backup_veeam"
	fptcloud_database_flavors "terraform-provider-fptcloud/fptcloud/database_flavors"
	fptcloud_flavor "terraform-provider-fptcloud/fptcloud/flavor"
	fptcloud_floating_ip "terraform-provider-fptcloud/fptcloud/floating-ip"
	fptcloud_floating_ip_association "terraform-provider-fptcloud/fptcloud/floating-ip-association"
	fptcloud_image "terraform-provider-fptcloud/fptcloud/image"
	fptcloud_instance "terraform-provider-fptcloud/fptcloud/instance"
	fptcloud_instance_group "terraform-provider-fptcloud/fptcloud/instance-group"
	fptcloud_instance_group_policy "terraform-provider-fptcloud/fptcloud/instance-group-policy"
	fptcloud_load_balancer_v2 "terraform-provider-fptcloud/fptcloud/load_balancer_v2"
	fptcloud_mfke_kubeconfig "terraform-provider-fptcloud/fptcloud/mfke-kubeconfig"
	fptcloud_mfke_storage_policy "terraform-provider-fptcloud/fptcloud/mfke-storage-policy"

	fptcloud_object_storage "terraform-provider-fptcloud/fptcloud/object-storage"
	fptcloud_security_group "terraform-provider-fptcloud/fptcloud/security-group"
	fptcloud_security_group_rule "terraform-provider-fptcloud/fptcloud/security-group-rule"
	fptcloud_snapshot "terraform-provider-fptcloud/fptcloud/snapshot"
	fptcloud_ssh "terraform-provider-fptcloud/fptcloud/ssh"
	fptcloud_storage "terraform-provider-fptcloud/fptcloud/storage"
	fptcloud_storage_policy "terraform-provider-fptcloud/fptcloud/storage-policy"
	fptcloud_subnet "terraform-provider-fptcloud/fptcloud/subnet"
	fptcloud_tagging "terraform-provider-fptcloud/fptcloud/tagging"
	fptcloud_vgpu "terraform-provider-fptcloud/fptcloud/vgpu"
	fptcloud_vpc "terraform-provider-fptcloud/fptcloud/vpc"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

var (
	// ProviderVersion is the version of the provider to set in the User-Agent header
	ProviderVersion = "dev"

	// ProdAPI is the Base URL for Fptcloud Production API
	ProdAPI = common.DefaultApiUrl
)

// Provider fptcloud provider
func Provider() *schema.Provider {
	p := &schema.Provider{
		Schema: map[string]*schema.Schema{
			"token": {
				Type:        schema.TypeString,
				Required:    true,
				DefaultFunc: schema.EnvDefaultFunc("FPTCLOUD_TOKEN", ""),
				Description: "This is the Fpt cloud API token. Alternatively, this can also be specified using `FPTCLOUD_TOKEN` environment variable.",
			},
			"tenant_name": {
				Type:        schema.TypeString,
				Required:    true,
				DefaultFunc: schema.EnvDefaultFunc("FPTCLOUD_TENANT_NAME", ""),
				Description: "The tenant name to use",
			},
			"region": {
				Type:        schema.TypeString,
				Required:    true,
				DefaultFunc: schema.EnvDefaultFunc("FPTCLOUD_REGION", ""),
				Description: "The region to use (VN/HAN | VN/SGN | JP/JCSI2)",
			},
			"api_endpoint": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("FPTCLOUD_API_URL", ProdAPI),
				Description: "The URL to use",
			},
			"timeout": {
				Type:        schema.TypeInt,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("FPTCLOUD_TIMEOUT", 15),
				Description: "Timeout in minutes (optional)",
			},
		},
		DataSourcesMap: map[string]*schema.Resource{
			"fptcloud_storage_policy":                         fptcloud_storage_policy.DataSourceStoragePolicy(),
			"fptcloud_mfke_storage_policy":                    fptcloud_mfke_storage_policy.DataSourceMfkeStoragePolicy(),
			"fptcloud_mfke_kubeconfig":                        fptcloud_mfke_kubeconfig.DataSourceMfkeKubeconfig(),
			"fptcloud_storage":                                fptcloud_storage.DataSourceStorage(),
			"fptcloud_storages":                               fptcloud_storage.DataSourceStorages(),
			"fptcloud_ssh_key":                                fptcloud_ssh.DataSourceSSHKey(),
			"fptcloud_vpc":                                    fptcloud_vpc.NewDataSource(),
			"fptcloud_flavor":                                 fptcloud_flavor.DataSourceFlavor(),
			"fptcloud_database_flavors":                       fptcloud_database_flavors.DataSourceDatabaseFlavor(),
			"fptcloud_image":                                  fptcloud_image.DataSourceImage(),
			"fptcloud_security_group":                         fptcloud_security_group.DataSourceSecurityGroup(),
			"fptcloud_security_groups":                        fptcloud_security_group.DataSourceSecurityGroups(),
			"fptcloud_instance":                               fptcloud_instance.DataSourceInstance(),
			"fptcloud_instances":                              fptcloud_instance.DataSourceInstances(),
			"fptcloud_instance_group_policy":                  fptcloud_instance_group_policy.DataSourceInstanceGroupPolicy(),
			"fptcloud_instance_group":                         fptcloud_instance_group.DataSourceInstanceGroup(),
			"fptcloud_floating_ip":                            fptcloud_floating_ip.DataSourceFloatingIp(),
			"fptcloud_subnet":                                 fptcloud_subnet.DataSourceSubnet(),
			"fptcloud_object_storage_access_key":              fptcloud_object_storage.DataSourceAccessKey(),
			"fptcloud_object_storage_sub_user":                fptcloud_object_storage.DataSourceSubUser(),
			"fptcloud_object_storage_bucket":                  fptcloud_object_storage.DataSourceBucket(),
			"fptcloud_object_storage_bucket_policy":           fptcloud_object_storage.DataSourceBucketPolicy(),
			"fptcloud_object_storage_bucket_cors":             fptcloud_object_storage.DataSourceBucketCors(),
			"fptcloud_object_storage_bucket_versioning":       fptcloud_object_storage.DataSourceBucketVersioning(),
			"fptcloud_object_storage_bucket_lifecycle":        fptcloud_object_storage.DataSourceBucketLifecycle(),
			"fptcloud_object_storage_bucket_static_website":   fptcloud_object_storage.DataSourceBucketStaticWebsite(),
			"fptcloud_object_storage_sub_user_detail":         fptcloud_object_storage.DataSourceSubUserDetail(),
			"fptcloud_s3_service_enable":                      fptcloud_object_storage.DataSourceS3ServiceEnableResponse(),
			"fptcloud_object_storage_bucket_acl":              fptcloud_object_storage.DataSourceBucketAcl(),
			"fptcloud_object_storage_iam_user":                fptcloud_object_storage.DataSourceIamUser(),
			"fptcloud_object_storage_iam_user_detail":         fptcloud_object_storage.DataSourceIamUserDetail(),
			"fptcloud_object_storage_iam_user_access_key":     fptcloud_object_storage.DataSourceIamUserAccessKey(),
			"fptcloud_object_storage_iam_user_policy":         fptcloud_object_storage.DataSourceIamUserPolicy(),
			"fptcloud_object_storage_iam_role":                fptcloud_object_storage.DataSourceIamRole(),
			"fptcloud_object_storage_iam_role_detail":         fptcloud_object_storage.DataSourceIamRoleDetail(),
			"fptcloud_object_storage_iam_role_policy":         fptcloud_object_storage.DataSourceIamRolePolicy(),
			"fptcloud_vgpu":                                   fptcloud_vgpu.DataSourceVGpu(),
			"fptcloud_load_balancer_v2_lbs":                   fptcloud_load_balancer_v2.DataSourceLoadBalancers(),
			"fptcloud_load_balancer_v2_lb":                    fptcloud_load_balancer_v2.DataSourceLoadBalancer(),
			"fptcloud_load_balancer_v2_listeners":             fptcloud_load_balancer_v2.DataSourceListeners(),
			"fptcloud_load_balancer_v2_listener":              fptcloud_load_balancer_v2.DataSourceListener(),
			"fptcloud_load_balancer_v2_pools":                 fptcloud_load_balancer_v2.DataSourcePools(),
			"fptcloud_load_balancer_v2_pool":                  fptcloud_load_balancer_v2.DataSourcePool(),
			"fptcloud_load_balancer_v2_certificates":          fptcloud_load_balancer_v2.DataSourceCertificates(),
			"fptcloud_load_balancer_v2_certificate":           fptcloud_load_balancer_v2.DataSourceCertificate(),
			"fptcloud_load_balancer_v2_l7_policies":           fptcloud_load_balancer_v2.DataSourceL7Policies(),
			"fptcloud_load_balancer_v2_l7_policy":             fptcloud_load_balancer_v2.DataSourceL7Policy(),
			"fptcloud_load_balancer_v2_l7_rules":              fptcloud_load_balancer_v2.DataSourceL7Rules(),
			"fptcloud_load_balancer_v2_l7_rule":               fptcloud_load_balancer_v2.DataSourceL7Rule(),
			"fptcloud_load_balancer_v2_sizes":                 fptcloud_load_balancer_v2.DataSourceSizes(),
			"fptcloud_tagging":                                fptcloud_tagging.DataSourceTagging(),
			"fptcloud_backup_veeam_job":                       fptcloud_backup_veeam.DataSourceBackupVeeamJob(),
			"fptcloud_backup_veeam_restore_points":            fptcloud_backup_veeam.DataSourceBackupVeeamRestorePoints(),
			"fptcloud_backup_veeam_restore_groups":            fptcloud_backup_veeam.DataSourceBackupVeeamRestoreGroups(),
			"fptcloud_backup_veeam_instant_recovery_sessions": fptcloud_backup_veeam.DataSourceBackupVeeamInstantRecoverySessions(),
			"fptcloud_backup_veeam_jobs":                      fptcloud_backup_veeam.DataSourceBackupVeeamJobs(),
			"fptcloud_backup_veeam_instances":                 fptcloud_backup_veeam.DataSourceBackupVeeamInstances(),
			"fptcloud_alert_notification_methods":             fptcloud_alert.DataSourceAlertNotificationMethods(),
			"fptcloud_backup_native_vm_jobs":                  fptcloud_backup_native.DataSourceVmJobs(),
			"fptcloud_backup_native_vm_restore_points":        fptcloud_backup_native.DataSourceVmRestorePoints(),
			"fptcloud_backup_native_volume_jobs":              fptcloud_backup_native.DataSourceVolumeJobs(),
			"fptcloud_backup_native_volume_restore_points":    fptcloud_backup_native.DataSourceVolumeRestorePoints(),
		},
		ResourcesMap: map[string]*schema.Resource{
			"fptcloud_storage":                                   fptcloud_storage.ResourceStorage(),
			"fptcloud_ssh_key":                                   fptcloud_ssh.ResourceSSHKey(),
			"fptcloud_security_group":                            fptcloud_security_group.ResourceSecurityGroup(),
			"fptcloud_security_group_rule":                       fptcloud_security_group_rule.ResourceSecurityGroupRule(),
			"fptcloud_instance":                                  fptcloud_instance.ResourceInstance(),
			"fptcloud_instance_group":                            fptcloud_instance_group.ResourceInstanceGroup(),
			"fptcloud_snapshot":                                  fptcloud_snapshot.ResourceSnapshot(),
			"fptcloud_floating_ip":                               fptcloud_floating_ip.ResourceFloatingIp(),
			"fptcloud_floating_ip_association":                   fptcloud_floating_ip_association.ResourceFloatingIpAssociation(),
			"fptcloud_subnet":                                    fptcloud_subnet.ResourceSubnet(),
			"fptcloud_object_storage_bucket":                     fptcloud_object_storage.ResourceBucket(),
			"fptcloud_object_storage_sub_user":                   fptcloud_object_storage.ResourceSubUser(),
			"fptcloud_object_storage_access_key":                 fptcloud_object_storage.ResourceAccessKey(),
			"fptcloud_object_storage_bucket_cors":                fptcloud_object_storage.ResourceBucketCors(),
			"fptcloud_object_storage_bucket_policy":              fptcloud_object_storage.ResourceBucketPolicy(),
			"fptcloud_object_storage_bucket_versioning":          fptcloud_object_storage.ResourceBucketVersioning(),
			"fptcloud_object_storage_bucket_static_website":      fptcloud_object_storage.ResourceBucketStaticWebsite(),
			"fptcloud_object_storage_bucket_acl":                 fptcloud_object_storage.ResourceBucketAcl(),
			"fptcloud_object_storage_sub_user_key":               fptcloud_object_storage.ResourceSubUserKeys(),
			"fptcloud_object_storage_bucket_lifecycle":           fptcloud_object_storage.ResourceBucketLifeCycle(),
			"fptcloud_object_storage_iam_user":                   fptcloud_object_storage.ResourceIamUser(),
			"fptcloud_object_storage_iam_user_access_key":        fptcloud_object_storage.ResourceIamUserAccessKey(),
			"fptcloud_object_storage_iam_user_policy":            fptcloud_object_storage.ResourceIamUserPolicy(),
			"fptcloud_object_storage_iam_role":                   fptcloud_object_storage.ResourceIamRole(),
			"fptcloud_object_storage_iam_role_policy":            fptcloud_object_storage.ResourceIamRolePolicy(),
			"fptcloud_load_balancer_v2_lb":                       fptcloud_load_balancer_v2.ResourceLoadBalancer(),
			"fptcloud_load_balancer_v2_listener":                 fptcloud_load_balancer_v2.ResourceListener(),
			"fptcloud_load_balancer_v2_pool":                     fptcloud_load_balancer_v2.ResourcePool(),
			"fptcloud_load_balancer_v2_certificate":              fptcloud_load_balancer_v2.ResourceCertificate(),
			"fptcloud_load_balancer_v2_l7_policy":                fptcloud_load_balancer_v2.ResourceL7Policy(),
			"fptcloud_load_balancer_v2_l7_rule":                  fptcloud_load_balancer_v2.ResourceL7Rule(),
			"fptcloud_tagging":                                   fptcloud_tagging.ResourceTagging(),
			"fptcloud_backup_veeam_job":                          fptcloud_backup_veeam.ResourceBackupVeeamJob(),
			"fptcloud_backup_veeam_restore":                      fptcloud_backup_veeam.ResourceBackupVeeamRestore(),
			"fptcloud_backup_veeam_restore_clone":                fptcloud_backup_veeam.ResourceBackupVeeamRestoreClone(),
			"fptcloud_backup_veeam_instant_recovery":             fptcloud_backup_veeam.ResourceBackupVeeamInstantRecovery(),
			"fptcloud_backup_native_vm_job":                      fptcloud_backup_native.ResourceVmJob(),
			"fptcloud_backup_native_volume_job":                  fptcloud_backup_native.ResourceVolumeJob(),
			"fptcloud_backup_native_vm_restore":                  fptcloud_backup_native.ResourceVmRestore(),
			"fptcloud_backup_native_volume_restore":              fptcloud_backup_native.ResourceVolumeRestore(),
			"fptcloud_backup_native_vm_job_run":                  fptcloud_backup_native.ResourceVmJobRun(),
			"fptcloud_backup_native_volume_job_run":              fptcloud_backup_native.ResourceVolumeJobRun(),
			"fptcloud_backup_native_vm_restore_points_purge":     fptcloud_backup_native.ResourceVmRestorePointsPurge(),
			"fptcloud_backup_native_volume_restore_points_purge": fptcloud_backup_native.ResourceVolumeRestorePointsPurge(),
		},
	}
	p.ConfigureContextFunc = func(ctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
		return providerConfigureContext(ctx, d, p.TerraformVersion)
	}
	return p
}

// Provider configuration
func providerConfigureContext(ctx context.Context, d *schema.ResourceData, terraformVersion string) (interface{}, diag.Diagnostics) {
	var diags diag.Diagnostics
	var regionValue, tokenValue, tenantNameValue, apiURL string
	var timeoutValue int
	var client *common.Client
	var err error

	if region, ok := d.GetOk("region"); ok {
		regionValue = region.(string)
	}

	if tenantName, ok := d.GetOk("tenant_name"); ok {
		tenantNameValue = tenantName.(string)
	}

	if token, ok := d.GetOk("token"); ok {
		tokenValue = token.(string)
	} else {
		return nil, diag.Errorf("[ERR] token not found")
	}

	if apiEndpoint, ok := d.GetOk("api_endpoint"); ok {
		apiURL = apiEndpoint.(string)
	} else {
		apiURL = ProdAPI
	}

	if timeout, ok := d.GetOk("timeout"); ok {
		timeoutValue = timeout.(int)
	} else {
		timeoutValue = 15 // Default 15 minutes
	}

	client, err = common.NewClientWithURL(tokenValue, apiURL, regionValue, tenantNameValue, timeoutValue)
	if err != nil {
		return nil, diag.FromErr(err)
	}

	client.SetUserAgent(&common.Component{Name: "Terraform", Version: terraformVersion})
	client.SetUserAgent(&common.Component{
		Name:    "terraform-provider-fptcloud",
		Version: ProviderVersion,
	})
	// Only this half of the muxed provider checks, so the warning is shown once.
	diags = append(diags, checkLatestVersion(ctx, ProviderVersion)...)

	log.Printf("[DEBUG] Fptcloud API URL: %s\n", apiURL)
	log.Printf("[DEBUG] Fptcloud tenant name: %s\n", tenantNameValue)
	return client, diags
}
