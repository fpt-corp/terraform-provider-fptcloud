package commons

import (
	"fmt"
	"net/url"
)

const ObjectStorageApiPrefix = "/v1/vmware/vpc"

var ApiPath = struct {
	SSH                        string
	Storage                    func(vpcId string) string
	CreateStorageAsync         func(vpcId string) string
	ResizeStorage              func(vpcId string) string
	DeleteStorageAsync         func(vpcId string, storageId string) string
	StorageUpdateAttached      func(vpcId string, storageId string) string
	UpdateStorageTags          func(vpcId string, storageId string) string
	StoragePolicy              func(vpcId string) string
	Flavor                     func(vpcId string) string
	GetFlavorByName            func(vpcId string) string
	Image                      func(vpcId string) string
	SecurityGroup              func(vpcId string) string
	UpdateSecurityGroupTags    func(vpcId string, securityGroupId string) string
	RenameSecurityGroup        func(vpcId string, securityGroupId string) string
	UpdateApplyToSecurityGroup func(vpcId string, securityGroupId string) string
	SecurityGroupRule          func(vpcId string, securityGroupRuleId string) string
	CreateSecurityGroupRule    func(vpcId string) string
	Instance                   func(vpcId string) string
	RenameInstance             func(vpcId string, instanceId string) string
	ChangeStatusInstance       func(vpcId string, instanceId string) string
	ResizeInstance             func(vpcId string, instanceId string) string
	InstanceStorages           func(vpcId string, instanceId string) string
	InstanceStoragesInfra      func(vpcId string, instanceId string) string
	ResizeInstanceRootDisk     func(vpcId string, instanceId string) string
	UpdateInstanceTags         func(vpcId string, instanceId string) string
	Snapshot                   func(vpcId string) string
	SnapshotDetail             func(vpcId string, snapshotId string) string
	SnapshotTags               func(vpcId string, snapshotId string) string
	ChangeBillingTypeInstance  func(vpcId string, instanceId string) string
	Tenant                     func(tenantName string) string
	Vpc                        func(tenantId string) string
	VMGroupPolicies            func(vpcId string) string
	CreateInstanceGroup        func(vpcId string) string
	FindInstanceGroup          func(vpcId string) string
	DeleteInstanceGroup        func(vpcId string, instanceGroupId string) string
	CreateFloatingIp           func(vpcId string) string
	FindFloatingIp             func(vpcId string, floatingIpId string) string
	FindFloatingIpByAddress    func(vpcId string) string
	ListFloatingIp             func(vpcId string) string
	DeleteFloatingIp           func(vpcId string, floatingIpId string) string
	UpdateFloatingIpTags       func(vpcId string, floatingIpId string) string
	ListIpAddress              func(vpcId string) string
	AssociateFloatingIp        func(vpcId string) string
	DisassociateFloatingIp     func(vpcId string, floatingIpId string) string
	CreateSubnet               func(vpcId string) string
	DeleteSubnet               func(vpcId string, subnetId string) string
	FindSubnetByName           func(vpcId string) string
	FindSubnet                 func(vpcId string, subnetId string) string
	UpdateSubnetTags           func(vpcId string, subnetId string) string
	EditSubnetDNS              func(vpcId string, subnetId string) string
	ListSubnets                func(vpcId string) string
	ListSubnetsIaas            func(vpcId string) string

	Subnet          func(vpcId string) string
	EdgeGatewayList func(vpcId string) string

	DatabaseGet             func(databaseId string) string
	DatabaseCreate          func() string
	DatabaseDelete          func(databaseId string) string
	DatabaseStop            func() string
	DatabaseStart           func() string
	DatabaseApplyTags       func() string
	DatabaseResizeInstance  func() string
	DatabaseStoragePolicies func(vpcId string) string
	DatabaseChangeIops      func() string
	DatabaseFlavor          func(vpcId string, isOSP string) string
	DatabaseList            func(vpcId string, page, pageSize int) string
	DatabaseVpcResources    func(vpcId string) string

	DatabaseAlertList          func(clusterId string) string
	DatabaseAlertCreate        func() string
	DatabaseAlertUpdate        func() string
	DatabaseActiveAutoscaling  func() string
	DatabaseComputeScaleGet    func(clusterId string) string
	DatabaseComputeScaleSet    func() string
	DatabaseStorageScaleGet    func(clusterId string) string
	DatabaseStorageScaleCreate func() string
	DatabaseStorageScaleUpdate func() string
	DatabaseDisableCompute     func() string
	DatabaseDisableStorage     func() string

	DatabaseBackupDetail     func(clusterId string) string
	DatabaseBackupCapacity   func() string
	DatabaseBackupDelete     func(clusterId string) string
	DatabaseBackupJobList    func(clusterId string) string
	DatabaseBackupJobCreate  func() string
	DatabaseBackupJobUpdate  func() string
	DatabaseBackupJobDelete  func(jobId int64) string
	DatabaseBackupJobRunNow  func(jobId int64) string
	DatabaseBackupActionsLog func(clusterId string, page, pageSize int) string
	DatabaseRestorePoints    func(clusterId string, page, pageSize int) string
	DatabaseRestoredClusters func(clusterId string, page, pageSize int) string
	DatabaseRestoreCreate    func() string

	DatabaseProxyList    func(clusterId string, page, pageSize int) string
	DatabaseProxyDetail  func(lbClusterId string) string
	DatabaseProxyTypes   func(clusterId string) string
	DatabaseProxyCreate  func() string
	DatabaseProxyRestart func() string
	DatabaseProxyResize  func(lbClusterId string) string
	DatabaseProxyDelete  func(lbClusterId string) string

	VpcSyncInstances  func(vpcId string) string
	VpcSyncStorages   func(vpcId string) string
	VpcSyncStoragesV2 func(vpcId string) string

	ListVmInstances    func(vpcId string, page, pageSize int) string
	ListSecurityGroups func(vpcId string, page, pageSize int) string
	ListStorages       func(vpcId string, page, pageSize int) string

	// Dedicated FKE
	DedicatedFKEList           func(vpcId string, page, pageSize int) string
	DedicatedFKEGet            func(vpcId string, clusterId string) string
	DedicatedFKEUpgradeVersion func(vpcId string, clusterId string) string
	DedicatedFKEManagement     func(vpcId string, clusterId string) string

	// Managed FKE
	ManagedFKEList                      func(vpcId string, page int, pageSize int, infraType string) string
	ManagedFKEListV2                    func(vpcId string, page int, pageSize int, infraType string) string
	ManagedFKEGet                       func(vpcId string, platform string, clusterId string) string
	ManagedFKEGetV2                     func(vpcId string, platform string, clusterId string) string
	ManagedFKEDelete                    func(vpcId string, platform string, clusterName string) string
	ManagedFKEDeleteV2                  func(vpcId string, platform string, clusterName string) string
	ManagedFKECreate                    func(vpcId string, platform string) string
	ManagedFKECreateV2                  func(vpcId string, platform string) string
	ManagedFKEUpgradeVersion            func(vpcId string, platform string, clusterId string, targetVersion string) string
	ManagedFKEUpgradeVersionV2          func(vpcId string, platform string, clusterId string, targetVersion string) string
	ManagedFKEHibernate                 func(vpcId string, platform string, clusterId string, isWakeup bool) string
	ManagedFKEHibernateV2               func(vpcId string, platform string, clusterId string, isWakeup bool) string
	ManagedFKEHibernationSchedules      func(vpcId string, platform string, clusterId string) string
	ManagedFKEHibernationSchedulesV2    func(vpcId string, platform string, clusterId string) string
	ManagedFKEAutoUpgradeVersion        func(vpcId string, platform string, clusterId string) string
	ManagedFKEAutoUpgradeVersionV2      func(vpcId string, platform string, clusterId string) string
	ManagedFKEConfigWorker              func(vpcId string, platform string, clusterId string) string
	ManagedFKEConfigWorkerV2            func(vpcId string, platform string, clusterId string) string
	ManagedFKEUpdateEndpointCIDR        func(vpcId string, platform string, clusterId string) string
	ManagedFKEUpdateEndpointCIDRV2      func(vpcId string, platform string, clusterId string) string
	ManagedFKEUpdateClusterAutoscaler   func(vpcId string, platform string, clusterId string) string
	ManagedFKEUpdateClusterAutoscalerV2 func(vpcId string, platform string, clusterId string) string
	ManagedFKEConfigInternalSubnetLb    func(vpcId string, platform string, clusterId string) string
	ManagedFKEEditMultipleNetwork       func(vpcId string, platform string, clusterId string) string
	ManagedFKEEditMultipleNetworkV2     func(vpcId string, platform string, clusterId string) string
	ManagedFKEConfigInternalSubnetLbV2  func(vpcId string, platform string, clusterId string) string
	ManagedFKECheckEnableServiceAccount func(vpcId string, platform string) string
	ManagedFKECheckQuotaResource        func(vpcId string, platform string) string
	ManagedFKEStoragePolicy             func(vpcId string, platform string) string
	ManagedFKEStoragePolicyV2           func(vpcId string, platform string) string
	ManagedFKEStoragePolicyVMW          func(vpcId string) string
	ManagedFKEKubeconfig                func(vpcId string, platform string, clusterId string) string
	ManagedFKETags                      func(vpcId string, platform string, clusterId string) string
	ManagedFKEK8sVersions               func(vpcId string, platform string) string

	// Managed GPU Cluster (Bare Metal Kubernetes, m-fke/<platform>/hpc)
	ManagedGpuClusterList                      func(vpcId string, page int, pageSize int, infraType string) string
	ManagedGpuClusterListV2                    func(vpcId string, page int, pageSize int, infraType string) string
	ManagedGpuClusterGet                       func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterGetV2                     func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterDelete                    func(vpcId string, platform string, clusterName string) string
	ManagedGpuClusterDeleteV2                  func(vpcId string, platform string, clusterName string) string
	ManagedGpuClusterCreate                    func(vpcId string, platform string) string
	ManagedGpuClusterCreateV2                  func(vpcId string, platform string) string
	ManagedGpuClusterConfigWorker              func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterConfigWorkerV2            func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterUpdateEndpointCIDR        func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterUpdateEndpointCIDRV2      func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterUpdateClusterAutoscaler   func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterUpdateClusterAutoscalerV2 func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterConfigInternalSubnetLb    func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterConfigInternalSubnetLbV2  func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterCheckEnableServiceAccount func(vpcId string, platform string) string
	ManagedGpuClusterCheckQuotaResource        func(vpcId string, platform string) string
	ManagedGpuClusterStoragePolicy             func(vpcId string) string
	ManagedGpuClusterKubeconfig                func(vpcId string, platform string, clusterId string) string
	ManagedGpuClusterK8sVersions               func(vpcId string, platform string) string
	ManagedGpuClusterK8sVersionsV2             func(vpcId string, platform string) string
	ManagedGpuClusterGpuDrivers                func(vpcId string, driverType string, zone string, k8sVersion string) string
	ManagedGpuClusterHpcSubnets                func(vpcId string, page int, pageSize int) string
	ManagedGpuClusterGpuSoftwareInstall        func(vpcId string, clusterName string) string
	ManagedGpuClusterGpuSoftwareInstallV2      func(vpcId string, clusterName string) string
	ManagedGpuClusterGpuSoftwareGet            func(vpcId string, clusterName string, tenantId string, region string) string
	ManagedGpuClusterGpuSoftwareGetV2          func(vpcId string, clusterName string, tenantId string, region string) string
	ManagedGpuClusterGpuSoftwareDelete         func(vpcId string, clusterName string, tenantId string) string
	ManagedGpuClusterGpuSoftwareDeleteV2       func(vpcId string, clusterName string, tenantId string) string
	ManagedGpuClusterGpuSoftwareActivate       func(vpcId string, clusterName string) string
	ManagedGpuClusterGpuSoftwareActivateV2     func(vpcId string, clusterName string) string
	ManagedGpuClusterMigProfiles               func(vpcId string, gpuType string, migMode string) string
	ManagedGpuClusterOperatorVersions          func(vpcId string) string
	ManagedKubernetesGpuSoftware               func(vpcId string, clusterName string, isV2 bool) string

	// GPU
	GetGPUInfo func(vpcId string) string

	// Object Storage
	// Common
	CheckS3ServiceEnable func(vpcId string) string

	// Bucket
	ListBuckets  func(vpcId, s3ServiceId string, page, pageSize int) string
	CreateBucket func(vpcId, s3ServiceId string) string
	DeleteBucket func(vpcId, s3ServiceId string) string
	// Bucket Policy
	GetBucketPolicy func(vpcId, s3ServiceId, bucketName string) string
	PutBucketPolicy func(vpcId, s3ServiceId, bucketName string) string
	// Bucket Static Website
	GetBucketWebsite          func(vpcId, s3ServiceId, bucketName string) string
	PutBucketWebsite          func(vpcId, s3ServiceId, bucketName string) string
	DeleteBucketStaticWebsite func(vpcId, s3ServiceId, bucketName string) string
	// Bucket Versioning
	GetBucketVersioning func(vpcId, s3ServiceId, bucketName string) string
	PutBucketVersioning func(vpcId, s3ServiceId, bucketName string) string
	// Bucket Lifecycle
	GetBucketLifecycle    func(vpcId, s3ServiceId, bucketName string, page, pageSize int) string
	PutBucketLifecycle    func(vpcId, s3ServiceId, bucketName string) string
	DeleteBucketLifecycle func(vpcId, s3ServiceId, bucketName string) string
	// Bucket CORS
	GetBucketCORS    func(vpcId, s3ServiceId, bucketName string, page, pageSize int) string
	PutBucketCORS    func(vpcId, s3ServiceId, bucketName string) string
	CreateBucketCors func(vpcId, s3ServiceId, bucketName string) string
	// Bucket ACL
	GetBucketAcl func(vpcId, s3ServiceId, bucketName string) string
	PutBucketAcl func(vpcId, s3ServiceId, bucketName string) string

	// Sub-user
	ListSubUsers           func(vpcId, s3ServiceId string, page, pageSize int) string
	CreateSubUser          func(vpcId, s3ServiceId string) string
	UpdateSubUser          func(vpcId, s3ServiceId, subUserId string) string
	DeleteSubUser          func(vpcId, s3ServiceId, subUserId string) string
	DetailSubUser          func(vpcId, s3ServiceId, subUserId string) string
	CreateSubUserAccessKey func(vpcId, s3ServiceId, subUserId string) string
	DeleteSubUserAccessKey func(vpcId, s3ServiceId, subUserId string) string
	// IAM user
	CreateIamUser          func(vpcId, s3ServiceId string) string
	GetIamUser             func(vpcId, s3ServiceId, userName string) string
	ListIamUsers           func(vpcId, s3ServiceId string, page, pageSize int) string
	DeleteIamUser          func(vpcId, s3ServiceId, userName string) string
	ListIamUserAccessKeys  func(vpcId, s3ServiceId, userName string) string
	CreateIamUserAccessKey func(vpcId, s3ServiceId, userName string) string
	DeleteIamUserAccessKey func(vpcId, s3ServiceId, userName, accessKeyId string) string
	GetIamUserPolicy       func(vpcId, s3ServiceId, userName string) string
	PutIamUserPolicy       func(vpcId, s3ServiceId, userName string) string
	DeleteIamUserPolicy    func(vpcId, s3ServiceId, userName string) string

	// IAM role
	CreateIamRole             func(vpcId, s3ServiceId string) string
	GetIamRole                func(vpcId, s3ServiceId, roleName string) string
	ListIamRoles              func(vpcId, s3ServiceId string, page, pageSize int) string
	UpdateIamRoleTrustedUsers func(vpcId, s3ServiceId, roleName string) string
	DeleteIamRole             func(vpcId, s3ServiceId, roleName string) string
	GetIamRolePolicy          func(vpcId, s3ServiceId, roleName string) string
	PutIamRolePolicy          func(vpcId, s3ServiceId, roleName string) string
	DeleteIamRolePolicy       func(vpcId, s3ServiceId, roleName string) string

	// Access Key
	ListAccessKeys  func(vpcId, s3ServiceId string) string
	CreateAccessKey func(vpcId, s3ServiceId string) string
	DeleteAccessKey func(vpcId, s3ServiceId string) string

	//LBv2
	//Load balancer
	ListLoadBalancers      func(vpcId string, page int, pageSize int) string
	GetLoadBalancer        func(vpcId string, loadBalancerId string) string
	ReadLoadBalancer       func(vpcId string, loadBalancerId string) string
	CreateLoadBalancer     func(vpcId string) string
	UpdateLoadBalancer     func(vpcId string, loadBalancerId string) string
	ResizeLoadBalancer     func(vpcId string, loadBalancerId string) string
	DeleteLoadBalancer     func(vpcId string, loadBalancerId string) string
	ManageLoadBalancerTags func(vpcId string, loadBalancerId string) string
	//Listener
	ListListeners  func(vpcId string, loadBalancerId string, page int, pageSize int) string
	GetListener    func(vpcId string, listenerId string) string
	ReadListener   func(vpcId string, listenerId string) string
	CreateListener func(vpcId string, loadBalancerId string) string
	UpdateListener func(vpcId string, listenerId string) string
	DeleteListener func(vpcId string, listenerId string) string
	//Pool
	ListPools  func(vpcId string, loadBalancerId string, page int, pageSize int) string
	GetPool    func(vpcId string, poolId string) string
	ReadPool   func(vpcId string, poolId string) string
	CreatePool func(vpcId string, loadBalancerId string) string
	UpdatePool func(vpcId string, poolId string) string
	DeletePool func(vpcId string, poolId string) string
	//Certificate
	ListCertificates  func(vpcId string, page int, pageSize int) string
	GetCertificate    func(vpcId string, certificateId string) string
	ReadCertificate   func(vpcId string, certificateId string) string
	CreateCertificate func(vpcId string) string
	DeleteCertificate func(vpcId string, certificateId string) string
	//L7 policy
	ListL7Policies func(vpcId string, listenerId string) string
	GetL7Policy    func(vpcId string, listenerId string, policyId string) string
	ReadL7Policy   func(vpcId string, listenerId string, policyId string) string
	CreateL7Policy func(vpcId string, listenerId string) string
	UpdateL7Policy func(vpcId string, listenerId string, policyId string) string
	DeleteL7Policy func(vpcId string, listenerId string, policyId string) string
	//L7 rule
	ListL7Rules  func(vpcId string, listenerId string, policyId string) string
	GetL7Rule    func(vpcId string, listenerId string, policyId string, ruleId string) string
	ReadL7Rule   func(vpcId string, listenerId string, policyId string, ruleId string) string
	CreateL7Rule func(vpcId string, listenerId string, policyId string) string
	UpdateL7Rule func(vpcId string, listenerId string, policyId string, ruleId string) string
	DeleteL7Rule func(vpcId string, listenerId string, policyId string, ruleId string) string
	//Size
	ListSizes func(vpcId string) string

	// Tagging
	GetTag    func(tenantId, tagId string) string
	ListTags  func(tenantId string) string
	CreateTag func(tenantId string) string
	UpdateTag func(tenantId, tagId string) string
	DeleteTag func(tenantId, tagId string) string

	// Backup Veeam
	BackupVeeamCreateJob func(vpcId string) string
	BackupVeeamUpdateJob func(vpcId string, jobId string) string
	BackupVeeamJobDetail func(vpcId string, jobId string) string
	BackupVeeamListJobs  func(vpcId string, page int, pageSize int, name string, status string) string
	BackupVeeamDeleteJob func(vpcId string, jobId string) string
	BackupVeeamInstances func(vpcId string, notBackup bool, jobId string, status string) string

	// Backup Veeam - restore
	BackupVeeamRestoreGroups func(vpcId string, page int, pageSize int) string
	BackupVeeamRestorePoints func(vpcId string, jobId string, vmId string) string
	BackupVeeamRestore       func(vpcId string, restorePointId string) string
	BackupVeeamRestoreClone  func(vpcId string, restorePointId string) string

	// Backup Veeam - instant recovery
	BackupVeeamInstantRecoveryClone func(vpcId string, restorePointId string) string
	BackupVeeamMounts               func(vpcId string) string

	// Alert (used for the notification methods of a backup job)
	AlertNotificationMethods func(vpcId string, level string) string

	// Backup Native - v1 OSP native backup (VM jobs). User API only.
	BackupNativeVmList                func(vpcId string, page int, pageSize int) string
	BackupNativeVmCreate              func(vpcId string) string
	BackupNativeVmDetail              func(vpcId string, jobId string) string
	BackupNativeVmUpdate              func(vpcId string, jobId string) string
	BackupNativeVmDelete              func(vpcId string, jobId string) string
	BackupNativeVmSwitchSchedule      func(vpcId string) string
	BackupNativeVmStartBackup         func(vpcId string) string
	BackupNativeVmTaskProgress        func(vpcId string, taskId string) string
	BackupNativeVmRestorePoints       func(vpcId string, vmId string) string
	BackupNativeVmDeleteRestorePoints func(vpcId string, vmId string) string
	BackupNativeVmHistories           func(vpcId string, historyType string, page int, pageSize int) string
	BackupNativeVmRestore             func(vpcId string) string
	BackupNativeVmRestoreKeep         func(vpcId string) string
	BackupNativeVmSync                func(vpcId string) string
	BackupNativeFloatingIps           func(vpcId string, page int, pageSize int) string

	// Backup Native - v2 Backup Volume (volume jobs). User API only.
	BackupNativeVolumeJobs                func(vpcId string, page int, pageSize int) string
	BackupNativeVolumeJobCreate           func(vpcId string) string
	BackupNativeVolumeJob                 func(vpcId string, jobId string) string
	BackupNativeVolumeJobActions          func(vpcId string, jobId string) string
	BackupNativeVolumeJobExecutions       func(vpcId string, jobId string) string
	BackupNativeVolumeRestorePoints       func(vpcId string, volumeId string) string
	BackupNativeVolumeRestore             func(vpcId string, volumeId string) string
	BackupNativeVolumeHistory             func(vpcId string, page int, pageSize int) string
	BackupNativeVolumeDeleteRestorePoints func(vpcId string, volumeId string) string
}{
	SSH: "/v1/user/sshs",
	Storage: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/storage", vpcId)
	},
	// The portal console's create endpoint: it queues the create and answers
	// with the new id at once, where Storage (POST) blocks until the Celery
	// task finishes and times out on slow creates.
	CreateStorageAsync: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/create-storage", vpcId)
	},
	ResizeStorage: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/resize-storage", vpcId)
	},
	DeleteStorageAsync: func(vpcId string, storageId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/storage/%s/delete-storage", vpcId, storageId)
	},
	StorageUpdateAttached: func(vpcId string, storageId string) string {
		return fmt.Sprintf("/v2/vpc/%s/storage/%s/update-attached", vpcId, storageId)
	},
	UpdateStorageTags: func(vpcId string, storageId string) string {
		return fmt.Sprintf("/v2/vpc/%s/storage/%s/tags", vpcId, storageId)
	},
	StoragePolicy: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/storage-policies", vpcId)
	},
	Flavor: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/flavors", vpcId)
	},
	Image: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/images", vpcId)
	},
	SecurityGroup: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/security-group", vpcId)
	},
	UpdateSecurityGroupTags: func(vpcId string, securityGroupId string) string {
		return fmt.Sprintf("/v2/vpc/%s/security-group/%s/tags", vpcId, securityGroupId)
	},
	RenameSecurityGroup: func(vpcId string, securityGroupId string) string {
		return fmt.Sprintf("/v2/vpc/%s/security-group/%s/rename", vpcId, securityGroupId)
	},
	UpdateApplyToSecurityGroup: func(vpcId string, securityGroupId string) string {
		return fmt.Sprintf("/v2/vpc/%s/security-group/%s/apply-to", vpcId, securityGroupId)
	},
	SecurityGroupRule: func(vpcId string, securityGroupRuleId string) string {
		return fmt.Sprintf("/v2/vpc/%s/security-group-rule/%s", vpcId, securityGroupRuleId)
	},
	CreateSecurityGroupRule: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/security-group-rule", vpcId)
	},
	Instance: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/instance", vpcId)
	},
	RenameInstance: func(vpcId string, instanceId string) string {
		return fmt.Sprintf("/v2/vpc/%s/instance/%s/rename", vpcId, instanceId)
	},
	ChangeStatusInstance: func(vpcId string, instanceId string) string {
		return fmt.Sprintf("/v2/vpc/%s/instance/%s/change-status", vpcId, instanceId)
	},
	ResizeInstance: func(vpcId string, instanceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/compute/instance/%s/reconfigure-vm", vpcId, instanceId)
	},
	InstanceStorages: func(vpcId string, instanceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/compute/instance/%s/storagesv2", vpcId, instanceId)
	},
	InstanceStoragesInfra: func(vpcId string, instanceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/compute/instance/%s/storages", vpcId, instanceId)
	},
	ResizeInstanceRootDisk: func(vpcId string, instanceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/compute/instance/%s/storages/resize", vpcId, instanceId)
	},
	UpdateInstanceTags: func(vpcId string, instanceId string) string {
		return fmt.Sprintf("/v2/vpc/%s/instance/%s/tags", vpcId, instanceId)
	},
	Snapshot: func(vpcId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/instance-snapshots", vpcId)
	},
	SnapshotDetail: func(vpcId string, snapshotId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/instance-snapshots/%s", vpcId, snapshotId)
	},
	SnapshotTags: func(vpcId string, snapshotId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/compute/snapshot/%s/manage-tags", vpcId, snapshotId)
	},
	ChangeBillingTypeInstance: func(vpcId string, instanceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/compute/instance/%s/billing-type", vpcId, instanceId)
	},
	GetFlavorByName: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/flavor/find-by-name", vpcId)
	},
	Tenant: func(tenantName string) string {
		return fmt.Sprintf("/v2/tenant/%s", tenantName)
	},
	Vpc: func(tenantId string) string {
		return fmt.Sprintf("/v2/org/%s/vpc", tenantId)
	},
	VMGroupPolicies: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/vm-group-policies", vpcId)
	},
	CreateInstanceGroup: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/vm-group", vpcId)
	},
	FindInstanceGroup: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/vm-groups", vpcId)
	},
	DeleteInstanceGroup: func(vpcId string, instanceGroupId string) string {
		return fmt.Sprintf("/v2/vpc/%s/vm-group/%s", vpcId, instanceGroupId)
	},
	CreateFloatingIp: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/floating-ip", vpcId)
	},
	FindFloatingIp: func(vpcId string, floatingIpId string) string {
		return fmt.Sprintf("/v2/vpc/%s/floating-ip/%s", vpcId, floatingIpId)
	},
	FindFloatingIpByAddress: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/floating-ip-address", vpcId)
	},
	ListFloatingIp: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/floating-ips", vpcId)
	},
	DeleteFloatingIp: func(vpcId string, floatingIpId string) string {
		return fmt.Sprintf("/v2/vpc/%s/floating-ip/%s/release", vpcId, floatingIpId)
	},
	UpdateFloatingIpTags: func(vpcId string, floatingIpId string) string {
		return fmt.Sprintf("/v2/vpc/%s/floating-ip/%s/tags", vpcId, floatingIpId)
	},
	AssociateFloatingIp: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/floating-ip/associate", vpcId)
	},
	DisassociateFloatingIp: func(vpcId string, floatingIpId string) string {
		return fmt.Sprintf("/v2/vpc/%s/floating-ip/%s/disassociate", vpcId, floatingIpId)
	},
	CreateSubnet: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/networks", vpcId)
	},
	DeleteSubnet: func(vpcId string, subnetId string) string {
		return fmt.Sprintf("/v2/vpc/%s/network/%s", vpcId, subnetId)
	},
	FindSubnetByName: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/network-by-name", vpcId)
	},
	FindSubnet: func(vpcId string, subnetId string) string {
		return fmt.Sprintf("/v2/vpc/%s/network/%s", vpcId, subnetId)
	},
	UpdateSubnetTags: func(vpcId string, subnetId string) string {
		return fmt.Sprintf("/v2/vpc/%s/network/%s/tags", vpcId, subnetId)
	},
	EditSubnetDNS: func(vpcId string, subnetId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/network/%s/edit-dns", vpcId, subnetId)
	},
	ListSubnets: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/networks", vpcId)
	},
	ListSubnetsIaas: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/networks-iaas", vpcId)
	},

	Subnet: func(vpcId string) string { return fmt.Sprintf("/v1/vmware/vpc/%s/network/subnets", vpcId) },

	EdgeGatewayList: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/edge_gateway/list", vpcId)
	},

	DatabaseGet: func(databaseId string) string {
		return fmt.Sprintf("/v1/xplat/database/management/cluster/detail/%s", databaseId)
	},
	DatabaseCreate: func() string {
		return "/v1/xplat/database/provision/create"
	},
	DatabaseDelete: func(databaseId string) string {
		return fmt.Sprintf("/v1/xplat/database/provision/delete/%s", databaseId)
	},
	DatabaseStop: func() string {
		return "/v1/xplat/database/management/cluster/stop"
	},
	DatabaseStart: func() string {
		return "/v1/xplat/database/management/cluster/start"
	},
	DatabaseApplyTags: func() string {
		return "/v1/xplat/database/management/tagging/cluster/apply-tag"
	},
	DatabaseResizeInstance: func() string {
		return "/v1/xplat/database/configure_management/cluster/resize_instance"
	},
	DatabaseChangeIops: func() string {
		return "/v1/xplat/database/configure_management/change_iops"
	},
	DatabaseStoragePolicies: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/storage-policies", vpcId)
	},
	DatabaseFlavor: func(vpcId string, isOSP string) string {
		return fmt.Sprintf("/v1/xplat/database/configure_management/get_list_flavor_v2?vpc_id=%s&is_ops=%s", vpcId, isOSP)
	},
	DatabaseList: func(vpcId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/xplat/database/management/cluster/list/%s?page=%d&page_size=%d", vpcId, page, pageSize)
	},
	DatabaseVpcResources: func(vpcId string) string {
		return fmt.Sprintf("/v1/xplat/database/management/cluster/resource/%s", vpcId)
	},

	DatabaseAlertList: func(clusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/monitoring/alert/list?cluster_id=%s", clusterId)
	},
	DatabaseAlertCreate:       func() string { return "/v1/xplat/database/monitoring/alert/create" },
	DatabaseAlertUpdate:       func() string { return "/v1/xplat/database/monitoring/alert/update" },
	DatabaseActiveAutoscaling: func() string { return "/v1/xplat/database/configure_management/active-autoscaling" },
	DatabaseComputeScaleGet: func(clusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/configure_management/get_flavor/%s", clusterId)
	},
	DatabaseComputeScaleSet: func() string { return "/v1/xplat/database/configure_management/update_list_flavor" },
	DatabaseStorageScaleGet: func(clusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/monitoring/autoscaling/detail?cluster_id=%s", clusterId)
	},
	DatabaseStorageScaleCreate: func() string { return "/v1/xplat/database/monitoring/autoscaling/create" },
	DatabaseStorageScaleUpdate: func() string { return "/v1/xplat/database/monitoring/autoscaling/update" },
	DatabaseDisableCompute:     func() string { return "/v1/xplat/database/monitoring/autoscaling/disable-compute" },
	DatabaseDisableStorage:     func() string { return "/v1/xplat/database/monitoring/autoscaling/disable-storage" },

	DatabaseBackupDetail: func(clusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/backup/detail/%s", clusterId)
	},
	DatabaseBackupCapacity: func() string {
		return "/v1/xplat/database/backup/service/capacity"
	},
	DatabaseBackupDelete: func(clusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/backup/service/delete/%s", clusterId)
	},
	DatabaseBackupJobList: func(clusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/backup/service/job/list/%s", clusterId)
	},
	DatabaseBackupJobCreate: func() string {
		return "/v1/xplat/database/backup/service/job/create"
	},
	DatabaseBackupJobUpdate: func() string {
		return "/v1/xplat/database/backup/service/job/update"
	},
	DatabaseBackupJobDelete: func(jobId int64) string {
		return fmt.Sprintf("/v1/xplat/database/backup/service/job/delete/%d", jobId)
	},
	DatabaseBackupJobRunNow: func(jobId int64) string {
		return fmt.Sprintf("/v1/xplat/database/backup/service/job/runnow/%d", jobId)
	},
	DatabaseBackupActionsLog: func(clusterId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/xplat/database/restore/list-backup-request/%s?page=%d&page_size=%d&sort_by=created_time", clusterId, page, pageSize)
	},
	DatabaseRestorePoints: func(clusterId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/xplat/database/restore/list-restore-point/%s?page=%d&page_size=%d", clusterId, page, pageSize)
	},
	DatabaseRestoredClusters: func(clusterId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/xplat/database/restore/list-restore-cluster/%s?page=%d&page_size=%d", clusterId, page, pageSize)
	},
	DatabaseRestoreCreate: func() string {
		return "/v1/xplat/database/restore/create"
	},

	DatabaseProxyList: func(clusterId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/xplat/database/load-balancing/list/%s?page=%d&page_size=%d", clusterId, page, pageSize)
	},
	DatabaseProxyDetail: func(lbClusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/load-balancing/detail/%s", lbClusterId)
	},
	DatabaseProxyTypes: func(clusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/load-balancing/get-lb-type?cluster_id=%s", clusterId)
	},
	DatabaseProxyCreate: func() string {
		return "/v1/xplat/database/load-balancing/create"
	},
	DatabaseProxyRestart: func() string {
		return "/v1/xplat/database/load-balancing/restart"
	},
	DatabaseProxyResize: func(lbClusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/load-balancing/%s/resize", lbClusterId)
	},
	DatabaseProxyDelete: func(lbClusterId string) string {
		return fmt.Sprintf("/v1/xplat/database/load-balancing/delete/%s", lbClusterId)
	},

	VpcSyncInstances: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/compute/instances/async", vpcId)
	},
	VpcSyncStorages: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/storages/sync", vpcId)
	},
	VpcSyncStoragesV2: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/storages/sync/v2", vpcId)
	},
	ListVmInstances: func(vpcId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/compute/instances?page=%d&page_size=%d&sort_field=&sort_order=asc&with_flavor=true", vpcId, page, pageSize)
	},
	ListSecurityGroups: func(vpcId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/security-groups?page=%d&page_size=%d&sort_field=&sort_order=asc", vpcId, page, pageSize)
	},
	ListStorages: func(vpcId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/storages?page=%d&page_size=%d", vpcId, page, pageSize)
	},

	DedicatedFKEList: func(vpcId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/kubernetes?page=%d&page_size=%d", vpcId, page, pageSize)
	},
	DedicatedFKEGet: func(vpcId string, clusterId string) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/cluster/%s?page=1&page_size=25", vpcId, clusterId)
	},
	DedicatedFKEUpgradeVersion: func(vpcId string, clusterId string) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/cluster/%s/upgrade-version", vpcId, clusterId)
	},
	DedicatedFKEManagement: func(vpcId string, clusterId string) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/kubernetes/%s/management", vpcId, clusterId)
	},

	ManagedFKEList: func(vpcId string, page int, pageSize int, infraType string) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/m-fke/%s/get-shoot-cluster/shoots?page=%d&page_size=%d", vpcId, infraType, page, pageSize)
	},
	ManagedFKEListV2: func(vpcId string, page int, pageSize int, infraType string) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/m-fke/%s/v2/get-shoot-cluster/shoots?page=%d&page_size=%d", vpcId, infraType, page, pageSize)
	},
	ManagedFKEDelete: func(vpcId string, platform string, clusterName string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/delete-shoot-cluster/shoots/%s",
			vpcId, platform, clusterName,
		)
	},
	ManagedFKEDeleteV2: func(vpcId string, platform string, clusterName string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/delete-shoot-cluster/shoots/%s",
			vpcId, platform, clusterName,
		)
	},
	ManagedFKECreate: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/create-cluster",
			vpcId, platform,
		)
	},
	// ManagedFKECreateV2 is the create-cluster endpoint required for clusters
	// running Kubernetes >= 1.33 (currently only used for OSP, but the path
	// takes platform so it can be reused once other platforms need it too).
	ManagedFKECreateV2: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/create-cluster",
			vpcId, platform,
		)
	},
	ManagedFKEGet: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/get-shoot-specific/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEGetV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/get-shoot-specific/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEUpgradeVersion: func(vpcId string, platform string, clusterId string, targetVersion string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/upgrade_version_cluster/shoots/%s/k8s-version/%s",
			vpcId, platform, clusterId, targetVersion,
		)
	},
	ManagedFKEUpgradeVersionV2: func(vpcId string, platform string, clusterId string, targetVersion string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/upgrade_version_cluster/shoots/%s/k8s-version/%s",
			vpcId, platform, clusterId, targetVersion,
		)
	},
	ManagedFKEHibernate: func(vpcId string, platform string, clusterId string, isWakeup bool) string {
		action := "hibernate"
		if isWakeup {
			action = "wakeup"
		}
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hibernation-cluster/shoots/%s/%s",
			vpcId, platform, clusterId, action,
		)
	},
	ManagedFKEHibernateV2: func(vpcId string, platform string, clusterId string, isWakeup bool) string {
		action := "hibernate"
		if isWakeup {
			action = "wakeup"
		}
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/hibernation-cluster/shoots/%s/%s",
			vpcId, platform, clusterId, action,
		)
	},
	ManagedFKEHibernationSchedules: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hibernation-cluster/shoots/%s/schedules",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEHibernationSchedulesV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/hibernation-cluster/shoots/%s/schedules",
			vpcId, platform, clusterId,
		)
	},

	ManagedFKEAutoUpgradeVersion: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/config-auto-upgrade-version/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEAutoUpgradeVersionV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/config-auto-upgrade-version/shoots/%s",
			vpcId, platform, clusterId,
		)
	},

	ManagedFKETags: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/shoots/%s/tags",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEConfigWorker: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/configure-worker-cluster/shoots/%s/0",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEConfigWorkerV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/configure-worker-cluster/shoots/%s/0",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEUpdateEndpointCIDR: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/edit-private-cluster-ip/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEUpdateEndpointCIDRV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/edit-private-cluster-ip/shoots/%s",
			vpcId, platform, clusterId,
		)
	},

	ManagedFKEUpdateClusterAutoscaler: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/config-cluster-auto-scaling/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEUpdateClusterAutoscalerV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/config-cluster-auto-scaling/shoots/%s",
			vpcId, platform, clusterId,
		)
	},

	ManagedFKEEditMultipleNetwork: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/edit-multiple-network/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEEditMultipleNetworkV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/edit-multiple-network/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEConfigInternalSubnetLb: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/config-internal-subnet-lb/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedFKEConfigInternalSubnetLbV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/config-internal-subnet-lb/shoots/%s",
			vpcId, platform, clusterId,
		)
	},

	ManagedFKECheckEnableServiceAccount: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/check-enable-service-account",
			vpcId, platform,
		)
	},

	ManagedFKECheckQuotaResource: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/check-quota-resources",
			vpcId, platform,
		)
	},

	ManagedFKEStoragePolicy: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/storage-policies",
			vpcId, platform,
		)
	},
	// The m-fke storage-policies endpoints only exist for OSP. VMW VPCs list
	// their storage policies through the VMware API.
	ManagedFKEStoragePolicyVMW: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/storage-policies", vpcId)
	},
	ManagedFKEStoragePolicyV2: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/v2/storage-policies",
			vpcId, platform,
		)
	},

	ManagedFKEKubeconfig: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/get-kubeconfig/%s?direct=1",
			vpcId, platform, clusterId,
		)
	},
	// ManagedFKEK8sVersions lists the Kubernetes versions the region offers,
	// with flags saying which ones can still be chosen for a new cluster.
	ManagedFKEK8sVersions: func(vpcId string, platform string) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/m-fke/%s/get_k8s_versions", vpcId, platform)
	},

	// Managed GPU Cluster (Bare Metal Kubernetes). Same shape as the Managed FKE
	// endpoints above, but served under the /hpc sub-path of the platform segment.
	ManagedGpuClusterList: func(vpcId string, page int, pageSize int, infraType string) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/get-shoot-cluster/shoots?page=%d&page_size=%d", vpcId, infraType, page, pageSize)
	},
	ManagedGpuClusterListV2: func(vpcId string, page int, pageSize int, infraType string) string {
		return fmt.Sprintf("/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/get-shoot-cluster/shoots?page=%d&page_size=%d", vpcId, infraType, page, pageSize)
	},
	ManagedGpuClusterDelete: func(vpcId string, platform string, clusterName string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/delete-shoot-cluster/shoots/%s",
			vpcId, platform, clusterName,
		)
	},
	ManagedGpuClusterDeleteV2: func(vpcId string, platform string, clusterName string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/delete-shoot-cluster/shoots/%s",
			vpcId, platform, clusterName,
		)
	},
	ManagedGpuClusterCreate: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/create-cluster",
			vpcId, platform,
		)
	},
	ManagedGpuClusterCreateV2: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/create-cluster",
			vpcId, platform,
		)
	},
	ManagedGpuClusterGet: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/get-shoot-specific/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterGetV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/get-shoot-specific/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterConfigWorker: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/configure-worker-cluster/shoots/%s/0",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterConfigWorkerV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/configure-worker-cluster/shoots/%s/0",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterUpdateEndpointCIDR: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/edit-private-cluster-ip/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterUpdateEndpointCIDRV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/edit-private-cluster-ip/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterUpdateClusterAutoscaler: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/config-cluster-auto-scaling/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterUpdateClusterAutoscalerV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/config-cluster-auto-scaling/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterConfigInternalSubnetLb: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/config-internal-subnet-lb/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterConfigInternalSubnetLbV2: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/config-internal-subnet-lb/shoots/%s",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterCheckEnableServiceAccount: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/check-enable-service-account",
			vpcId, platform,
		)
	},
	ManagedGpuClusterCheckQuotaResource: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/check-quota-resources",
			vpcId, platform,
		)
	},
	ManagedGpuClusterStoragePolicy: func(vpcId string) string {
		return fmt.Sprintf(
			"/v1/internal/vpc/%s/find_storage_policy",
			vpcId,
		)
	},
	ManagedGpuClusterKubeconfig: func(vpcId string, platform string, clusterId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/get-kubeconfig/%s?direct=1",
			vpcId, platform, clusterId,
		)
	},
	ManagedGpuClusterK8sVersions: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/get_k8s_versions",
			vpcId, platform,
		)
	},
	ManagedGpuClusterK8sVersionsV2: func(vpcId string, platform string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke/vpc/%s/m-fke/%s/hpc/v2/get_k8s_versions",
			vpcId, platform,
		)
	},
	ManagedGpuClusterGpuDrivers: func(vpcId string, driverType string, zone string, k8sVersion string) string {
		return fmt.Sprintf(
			"/v2/xplat/fke-gpu/common/vpc/%s/gpu-drivers?driver_type=%s&zone=%s&kubernetes_version=%s",
			vpcId, url.QueryEscape(driverType), url.QueryEscape(zone), url.QueryEscape(k8sVersion),
		)
	},
	ManagedGpuClusterHpcSubnets: func(vpcId string, page int, pageSize int) string {
		return fmt.Sprintf(
			"/v2/vmware/vpc/%s/hpc/subnets?page=%d&pageSize=%d",
			vpcId, page, pageSize,
		)
	},
	// GPU software (the second backend a bare-metal cluster lives in): installed
	// right after create-cluster, read/updated alongside worker-pool changes,
	// and deleted after the cluster itself. Note the path has no /m-fke segment.
	// Each endpoint comes in a v1 and a v2 form, matching whichever API family
	// the cluster itself was created with.
	ManagedGpuClusterGpuSoftwareInstall: func(vpcId string, clusterName string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke-gpu/common/vpc/%s/gpu-clusters/%s",
			vpcId, clusterName,
		)
	},
	ManagedGpuClusterGpuSoftwareInstallV2: func(vpcId string, clusterName string) string {
		return fmt.Sprintf(
			"/v2/xplat/fke-gpu/common/vpc/%s/gpu-clusters/%s",
			vpcId, clusterName,
		)
	},
	ManagedGpuClusterGpuSoftwareGet: func(vpcId string, clusterName string, tenantId string, region string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke-gpu/common/vpc/%s/gpu-clusters/%s?tenant_id=%s&region=%s",
			vpcId, clusterName, url.QueryEscape(tenantId), url.QueryEscape(region),
		)
	},
	ManagedGpuClusterGpuSoftwareGetV2: func(vpcId string, clusterName string, tenantId string, region string) string {
		return fmt.Sprintf(
			"/v2/xplat/fke-gpu/common/vpc/%s/gpu-clusters/%s?tenant_id=%s&region=%s",
			vpcId, clusterName, url.QueryEscape(tenantId), url.QueryEscape(region),
		)
	},
	ManagedGpuClusterGpuSoftwareDelete: func(vpcId string, clusterName string, tenantId string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke-gpu/common/vpc/%s/gpu-clusters/%s?tenant_id=%s",
			vpcId, clusterName, url.QueryEscape(tenantId),
		)
	},
	ManagedGpuClusterGpuSoftwareDeleteV2: func(vpcId string, clusterName string, tenantId string) string {
		return fmt.Sprintf(
			"/v2/xplat/fke-gpu/common/vpc/%s/gpu-clusters/%s?tenant_id=%s",
			vpcId, clusterName, url.QueryEscape(tenantId),
		)
	},
	ManagedGpuClusterGpuSoftwareActivate: func(vpcId string, clusterName string) string {
		return fmt.Sprintf(
			"/v1/xplat/fke-gpu/common/vpc/%s/gpu-clusters/%s/activate",
			vpcId, clusterName,
		)
	},
	ManagedGpuClusterGpuSoftwareActivateV2: func(vpcId string, clusterName string) string {
		return fmt.Sprintf(
			"/v2/xplat/fke-gpu/common/vpc/%s/gpu-clusters/%s/activate",
			vpcId, clusterName,
		)
	},
	ManagedGpuClusterMigProfiles: func(vpcId string, gpuType string, migMode string) string {
		return fmt.Sprintf(
			"/v2/xplat/fke-gpu/common/vpc/%s/mig-profiles?gpu_type=%s&mig_mode=%s",
			vpcId, url.QueryEscape(gpuType), url.QueryEscape(migMode),
		)
	},
	ManagedKubernetesGpuSoftware: func(vpcId string, clusterName string, isV2 bool) string {
		version := "v1"
		if isV2 {
			version = "v2"
		}
		return fmt.Sprintf(
			"/%s/xplat/fke-gpu/common/m-fke/vpc/%s/gpu-clusters/%s",
			version, vpcId, clusterName,
		)
	},
	ManagedGpuClusterOperatorVersions: func(vpcId string) string {
		return fmt.Sprintf(
			"/v2/xplat/fke-gpu/common/vpc/%s/operator-versions",
			vpcId,
		)
	},

	GetGPUInfo: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vgpu/list?vpc_id=%s", vpcId)
	},

	// Object Storage
	// Common
	CheckS3ServiceEnable: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/check-service-enabled?check_unlimited=undefined", vpcId)
	},

	// Bucket
	ListBuckets: func(vpcId, s3ServiceId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/buckets?page=%d&page_size=%d&s3_service_id=%s", vpcId, page, pageSize, s3ServiceId)
	},
	CreateBucket: func(vpcId, s3ServiceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/buckets/create", vpcId, s3ServiceId)
	},

	DeleteBucket: func(vpcId, s3ServiceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/buckets/delete", vpcId, s3ServiceId)
	},

	// Bucket Versioning
	GetBucketVersioning: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/get-versioning", vpcId, s3ServiceId, bucketName)
	},
	PutBucketVersioning: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/put-versioning", vpcId, s3ServiceId, bucketName)
	},
	// Bucket Policy
	GetBucketPolicy: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/get-policy", vpcId, s3ServiceId, bucketName)
	},
	PutBucketPolicy: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/put-policy", vpcId, s3ServiceId, bucketName)
	},
	// Bucket Static Website
	GetBucketWebsite: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/get-config", vpcId, s3ServiceId, bucketName)
	},
	PutBucketWebsite: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/put-config", vpcId, s3ServiceId, bucketName)
	},
	DeleteBucketStaticWebsite: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/delete-config", vpcId, s3ServiceId, bucketName)
	},
	// Bucket Lifecycle
	GetBucketLifecycle: func(vpcId, s3ServiceId, bucketName string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/lifecycles?page=%d&page_size=%d", vpcId, s3ServiceId, bucketName, page, pageSize)
	},
	PutBucketLifecycle: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/create-bucket-lifecycle-configuration", vpcId, s3ServiceId, bucketName)
	},
	DeleteBucketLifecycle: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/delete-bucket-lifecycle-configuration", vpcId, s3ServiceId, bucketName)
	},
	// Bucket CORS
	GetBucketCORS: func(vpcId, s3ServiceId, bucketName string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/cors?page=%d&page_size=%d", vpcId, s3ServiceId, bucketName, page, pageSize)
	},
	PutBucketCORS: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/put-bucket-cors", vpcId, s3ServiceId, bucketName)
	},
	CreateBucketCors: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/create-bucket-cors", vpcId, s3ServiceId, bucketName)
	},
	// Bucket ACL
	GetBucketAcl: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/acl", vpcId, s3ServiceId, bucketName)
	},
	PutBucketAcl: func(vpcId, s3ServiceId, bucketName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/bucket/%s/acl", vpcId, s3ServiceId, bucketName)
	},
	// Sub-user
	ListSubUsers: func(vpcId, serviceId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/sub-users/list?page=%d&page_size=%d", vpcId, serviceId, page, pageSize)
	},
	CreateSubUser: func(vpcId, s3ServiceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/sub-users/create", vpcId, s3ServiceId)
	},
	UpdateSubUser: func(vpcId, s3ServiceId, subUserId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/sub-users/%s/update", vpcId, subUserId)
	},
	DeleteSubUser: func(vpcId, s3ServiceId, subUserId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/sub-users/%s/delete", vpcId, s3ServiceId, subUserId)
	},
	DetailSubUser: func(vpcId, s3ServiceId, subUserId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/sub-users/%s/detail", vpcId, s3ServiceId, subUserId)
	},
	// Sub-user Access Key
	CreateSubUserAccessKey: func(vpcId, s3ServiceId, subUserId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/sub-users/%s/credentials/create", vpcId, s3ServiceId, subUserId)
	},
	DeleteSubUserAccessKey: func(vpcId, s3ServiceId, subUserId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/sub-users/%s/credentials/delete", vpcId, s3ServiceId, subUserId)
	},

	// IAM user
	CreateIamUser: func(vpcId, s3ServiceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/create", vpcId, s3ServiceId)
	},
	GetIamUser: func(vpcId, s3ServiceId, userName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/%s/detail", vpcId, s3ServiceId, userName)
	},
	ListIamUsers: func(vpcId, s3ServiceId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/list?page=%d&page_size=%d", vpcId, s3ServiceId, page, pageSize)
	},
	DeleteIamUser: func(vpcId, s3ServiceId, userName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/%s/delete", vpcId, s3ServiceId, userName)
	},
	ListIamUserAccessKeys: func(vpcId, s3ServiceId, userName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/%s/access-keys/list", vpcId, s3ServiceId, userName)
	},
	CreateIamUserAccessKey: func(vpcId, s3ServiceId, userName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/%s/access-keys/create", vpcId, s3ServiceId, userName)
	},
	DeleteIamUserAccessKey: func(vpcId, s3ServiceId, userName, accessKeyId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/%s/access-keys/%s/delete", vpcId, s3ServiceId, userName, accessKeyId)
	},
	GetIamUserPolicy: func(vpcId, s3ServiceId, userName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/%s/policy", vpcId, s3ServiceId, userName)
	},
	PutIamUserPolicy: func(vpcId, s3ServiceId, userName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/%s/policy", vpcId, s3ServiceId, userName)
	},
	DeleteIamUserPolicy: func(vpcId, s3ServiceId, userName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-users/%s/policy", vpcId, s3ServiceId, userName)
	},

	// IAM role
	CreateIamRole: func(vpcId, s3ServiceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-roles/create", vpcId, s3ServiceId)
	},
	GetIamRole: func(vpcId, s3ServiceId, roleName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-roles/%s/detail", vpcId, s3ServiceId, roleName)
	},
	ListIamRoles: func(vpcId, s3ServiceId string, page, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-roles/list?page=%d&page_size=%d", vpcId, s3ServiceId, page, pageSize)
	},
	UpdateIamRoleTrustedUsers: func(vpcId, s3ServiceId, roleName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-roles/%s/trusted-users", vpcId, s3ServiceId, roleName)
	},
	DeleteIamRole: func(vpcId, s3ServiceId, roleName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-roles/%s/delete", vpcId, s3ServiceId, roleName)
	},
	GetIamRolePolicy: func(vpcId, s3ServiceId, roleName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-roles/%s/policy", vpcId, s3ServiceId, roleName)
	},
	PutIamRolePolicy: func(vpcId, s3ServiceId, roleName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-roles/%s/policy", vpcId, s3ServiceId, roleName)
	},
	DeleteIamRolePolicy: func(vpcId, s3ServiceId, roleName string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/iam-roles/%s/policy", vpcId, s3ServiceId, roleName)
	},

	// Access Key
	ListAccessKeys: func(vpcId, s3ServiceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/user/credentials?s3_service_id=%s", vpcId, s3ServiceId)
	},
	CreateAccessKey: func(vpcId, s3ServiceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/user/credentials", vpcId, s3ServiceId)
	},
	DeleteAccessKey: func(vpcId, s3ServiceId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/s3/%s/user/credentials/delete", vpcId, s3ServiceId)
	},

	//LBv2
	//Load balancer
	ListLoadBalancers: func(vpcId string, page int, pageSize int) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/list?page=%d&page_size=%d", vpcId, page, pageSize)
	},
	GetLoadBalancer: func(vpcId string, loadBalancerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s", vpcId, loadBalancerId)
	},
	ReadLoadBalancer: func(vpcId string, loadBalancerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s/read", vpcId, loadBalancerId)
	},
	CreateLoadBalancer: func(vpcId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/create", vpcId)
	},
	UpdateLoadBalancer: func(vpcId string, loadBalancerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s/update", vpcId, loadBalancerId)
	},
	ResizeLoadBalancer: func(vpcId string, loadBalancerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s/resize", vpcId, loadBalancerId)
	},
	DeleteLoadBalancer: func(vpcId string, loadBalancerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s/delete", vpcId, loadBalancerId)
	},
	ManageLoadBalancerTags: func(vpcId string, loadBalancerId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/load_balancer_v2/%s/manage-tags", vpcId, loadBalancerId)
	},

	//Listener
	ListListeners: func(vpcId string, loadBalancerId string, page int, pageSize int) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s/listeners/list?page=%d&page_size=%d", vpcId, loadBalancerId, page, pageSize)
	},
	GetListener: func(vpcId string, listenerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s", vpcId, listenerId)
	},
	CreateListener: func(vpcId string, loadBalancerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s/listeners/create", vpcId, loadBalancerId)
	},
	UpdateListener: func(vpcId string, listenerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/update", vpcId, listenerId)
	},
	DeleteListener: func(vpcId string, listenerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/delete", vpcId, listenerId)
	},

	//Pool
	ListPools: func(vpcId string, loadBalancerId string, page int, pageSize int) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s/pools/list?page=%d&page_size=%d", vpcId, loadBalancerId, page, pageSize)
	},
	GetPool: func(vpcId string, poolId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/pools/%s", vpcId, poolId)
	},
	CreatePool: func(vpcId string, loadBalancerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/%s/pools/create", vpcId, loadBalancerId)
	},
	UpdatePool: func(vpcId string, poolId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/pools/%s/update", vpcId, poolId)
	},
	DeletePool: func(vpcId string, poolId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/pools/%s/delete", vpcId, poolId)
	},

	//Certificate
	ListCertificates: func(vpcId string, page int, pageSize int) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/certificates?page=%d&page_size=%d", vpcId, page, pageSize)
	},
	GetCertificate: func(vpcId string, certificateId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/certificates/%s", vpcId, certificateId)
	},
	CreateCertificate: func(vpcId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/certificates/create", vpcId)
	},
	DeleteCertificate: func(vpcId string, certificateId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/certificates/%s/delete", vpcId, certificateId)
	},

	//L7 policy
	ListL7Policies: func(vpcId string, listenerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies", vpcId, listenerId)
	},
	GetL7Policy: func(vpcId string, listenerId string, policyId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/%s", vpcId, listenerId, policyId)
	},
	CreateL7Policy: func(vpcId string, listenerId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/create", vpcId, listenerId)
	},
	UpdateL7Policy: func(vpcId string, listenerId string, policyId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/%s/update", vpcId, listenerId, policyId)
	},
	DeleteL7Policy: func(vpcId string, listenerId string, policyId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/%s/delete", vpcId, listenerId, policyId)
	},

	//L7 rule
	ListL7Rules: func(vpcId string, listenerId string, policyId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/%s/rules", vpcId, listenerId, policyId)
	},
	GetL7Rule: func(vpcId string, listenerId string, policyId string, ruleId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/%s/rules/%s", vpcId, listenerId, policyId, ruleId)
	},
	CreateL7Rule: func(vpcId string, listenerId string, policyId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/%s/rules/create", vpcId, listenerId, policyId)
	},
	UpdateL7Rule: func(vpcId string, listenerId string, policyId string, ruleId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/%s/rules/%s/update", vpcId, listenerId, policyId, ruleId)
	},
	DeleteL7Rule: func(vpcId string, listenerId string, policyId string, ruleId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/listeners/%s/l7policies/%s/rules/%s/delete", vpcId, listenerId, policyId, ruleId)
	},

	//Size
	ListSizes: func(vpcId string) string {
		return fmt.Sprintf("/v2/vmware/vpc/%s/load_balancer_v2/sizes", vpcId)
	},

	// Tagging

	ListTags: func(tenantId string) string {
		return fmt.Sprintf("/v2/org/%s/tags", tenantId)
	},
	GetTag: func(tenantId, tagId string) string {
		return fmt.Sprintf("/v2/org/%s/tag/%s", tenantId, tagId)
	},
	CreateTag: func(tenantId string) string {
		return fmt.Sprintf("/v2/org/%s/tag/create", tenantId)
	},
	UpdateTag: func(tenantId, tagId string) string {
		return fmt.Sprintf("/v2/org/%s/tag/%s/update", tenantId, tagId)
	},
	DeleteTag: func(tenantId, tagId string) string {
		return fmt.Sprintf("/v2/org/%s/tag/%s/delete", tenantId, tagId)
	},

	// Backup Veeam
	// Three API quirks, reproduced verbatim:
	//   - detail uses "backup/job/" SINGULAR, every other path uses "backup/jobs/"
	//   - delete puts the job id AT THE END, not in the middle
	//   - update uses POST, not PUT
	BackupVeeamCreateJob: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/jobs/create", vpcId)
	},
	BackupVeeamUpdateJob: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/jobs/%s/update", vpcId, jobId)
	},
	BackupVeeamJobDetail: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/job/%s/detail", vpcId, jobId)
	},
	BackupVeeamListJobs: func(vpcId string, page int, pageSize int, name string, status string) string {
		path := fmt.Sprintf("/v1/vmware/vpc/%s/backup/jobs?page=%d&page_size=%d", vpcId, page, pageSize)
		if name != "" {
			path += "&name=" + url.QueryEscape(name)
		}
		if status != "" {
			path += "&status=" + url.QueryEscape(status)
		}
		return path
	},
	BackupVeeamDeleteJob: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/jobs/delete/%s", vpcId, jobId)
	},
	BackupVeeamInstances: func(vpcId string, notBackup bool, jobId string, status string) string {
		path := fmt.Sprintf("/v1/vmware/vpc/%s/backup/instances?page=1&page_size=9999", vpcId)
		if notBackup {
			path += "&not_backup=true"
		}
		if jobId != "" {
			path += "&job_id=" + url.QueryEscape(jobId)
		}
		if status != "" {
			path += "&status=" + url.QueryEscape(status)
		}
		return path
	},

	BackupVeeamRestoreGroups: func(vpcId string, page int, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/restores?page=%d&page_size=%d", vpcId, page, pageSize)
	},
	BackupVeeamRestorePoints: func(vpcId string, jobId string, vmId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/%s/%s/restorepoints", vpcId, jobId, vmId)
	},
	// The path segment is the RESTORE POINT id, the same value the request body
	// carries as restore_vm_point_id. The backend ignores the segment entirely
	// and reads only the body; the portal sends the id in both places, so this
	// does the same rather than inventing a third convention.
	BackupVeeamRestore: func(vpcId string, restorePointId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/restores/%s/restore", vpcId, restorePointId)
	},
	BackupVeeamRestoreClone: func(vpcId string, restorePointId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/restores/%s/restore/clone", vpcId, restorePointId)
	},

	// Instant recovery. The path segment is again the RESTORE POINT id and is
	// again ignored by the backend in favour of the body - same convention as
	// the two restore paths above. Note the inconsistency the backend itself
	// has: this one uses "restores/instant-recovery-clone", while the endpoints
	// that act on a live session use "vm-instant-recovery".
	//
	// There is a sibling endpoint, "restores/instant-recovery/{point}", that
	// mounts the backup in the instance's original location. It is not here on
	// purpose: the portal hides the option that would call it, so no customer
	// session has ever used that path.
	BackupVeeamInstantRecoveryClone: func(vpcId string, restorePointId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/restores/instant-recovery-clone/%s", vpcId, restorePointId)
	},
	BackupVeeamMounts: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/backup/vm-instant-recovery", vpcId)
	},

	// Alert
	AlertNotificationMethods: func(vpcId string, level string) string {
		if level == "" {
			level = "VPC"
		}
		return fmt.Sprintf("/v1/vmware/vpc/%s/alert/alarm-notification/list?level=%s", vpcId, url.QueryEscape(level))
	},

	// Backup Native - v1. The list needs both page and page_size; omitting
	// either makes the backend fail with HTTP 500 (ListBackupController.py:22).
	BackupNativeVmList: func(vpcId string, page int, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/list?page=%d&page_size=%d", vpcId, page, pageSize)
	},
	BackupNativeVmCreate: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/create", vpcId)
	},
	BackupNativeVmDetail: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/detail?backup_id=%s", vpcId, url.QueryEscape(jobId))
	},
	BackupNativeVmUpdate: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/%s/update", vpcId, jobId)
	},
	BackupNativeVmDelete: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/%s/delete", vpcId, jobId)
	},
	BackupNativeVmSwitchSchedule: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/switch_schedule", vpcId)
	},
	BackupNativeVmStartBackup: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/start_backup", vpcId)
	},
	BackupNativeVmTaskProgress: func(vpcId string, taskId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/task/%s/progress", vpcId, taskId)
	},
	BackupNativeVmRestorePoints: func(vpcId string, vmId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/restore_points/list?vm_id=%s", vpcId, url.QueryEscape(vmId))
	},
	// Deletes every restore point of the VM, under any job (blueprint.py:1350).
	BackupNativeVmDeleteRestorePoints: func(vpcId string, vmId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/instance/%s/restore_points", vpcId, vmId)
	},
	// Rows come back newest first only when both page and page_size are set
	// (ListHistoryController.py:17-73).
	BackupNativeVmHistories: func(vpcId string, historyType string, page int, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/histories/list?type=%s&page=%d&page_size=%d",
			vpcId, url.QueryEscape(historyType), page, pageSize)
	},
	BackupNativeVmRestore: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/restore", vpcId)
	},
	// The portal calls this "Restore keep"; the route is restore-new.
	BackupNativeVmRestoreKeep: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/restore-new", vpcId)
	},
	// The portal's backup list calls this every minute. Without full=true the
	// sync updates and removes records but adds none.
	BackupNativeVmSync: func(vpcId string) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/osp_native_backup/sync", vpcId)
	},
	// is_all=false leaves out floating IPs that are already in use, as the
	// portal's restore dialog does.
	BackupNativeFloatingIps: func(vpcId string, page int, pageSize int) string {
		return fmt.Sprintf("/v1/vmware/vpc/%s/ip-address?page=%d&page_size=%d&is_all=false", vpcId, page, pageSize)
	},

	// Backup Native - v2
	BackupNativeVolumeJobs: func(vpcId string, page int, pageSize int) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/backup-jobs?page=%d&page_size=%d", vpcId, page, pageSize)
	},
	BackupNativeVolumeJobCreate: func(vpcId string) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/backup-jobs", vpcId)
	},
	BackupNativeVolumeJob: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/backup-jobs/%s", vpcId, jobId)
	},
	BackupNativeVolumeJobActions: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/backup-jobs/%s/actions", vpcId, jobId)
	},
	BackupNativeVolumeJobExecutions: func(vpcId string, jobId string) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/backup-jobs/%s/executions", vpcId, jobId)
	},
	BackupNativeVolumeRestorePoints: func(vpcId string, volumeId string) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/backups?volume_id=%s", vpcId, url.QueryEscape(volumeId))
	},
	BackupNativeVolumeRestore: func(vpcId string, volumeId string) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/volumes/%s/restore", vpcId, volumeId)
	},
	BackupNativeVolumeHistory: func(vpcId string, page int, pageSize int) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/history/combined-history?page=%d&page_size=%d", vpcId, page, pageSize)
	},
	// Deletes every restore point of the volume, under any job
	// (user_api.py:571). The route says volume, not volumes.
	BackupNativeVolumeDeleteRestorePoints: func(vpcId string, volumeId string) string {
		return fmt.Sprintf("/v2/vpc/%s/backup-volume/volume/%s/restore_points", vpcId, volumeId)
	},
}
