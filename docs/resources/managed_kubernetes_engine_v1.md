---
page_title: "fptcloud_managed_kubernetes_engine_v1 Resource - FPT Cloud"
subcategory: "Managed Kubernetes Engine"
description: |-
  Manage managed FKE clusters.
---

# fptcloud_managed_kubernetes_engine_v1 (Resource)

Manage managed FKE clusters.

## Example Usage

### Basic Usage

```hcl
resource "fptcloud_managed_kubernetes_engine_v1" "example" {
  vpc_id       = "your-vpc-id"
  cluster_name = "example-cluster"
  network_id   = "your-network-id"
  k8s_version  = "1.35.12"

  pools {
    name             = "worker-pool-1"
    storage_profile  = "your-storage-profile"
    worker_type      = "your-worker-type"
    worker_disk_size = 40
    scale_min        = 1
    scale_max        = 3
  }
}
```

### Tagging a Cluster

Tags are referenced by ID. Look them up by key with the `fptcloud_tagging` data
source rather than hardcoding IDs, which differ per tenant:

```hcl
data "fptcloud_tagging" "environment" {
  key = "environment"
}

data "fptcloud_tagging" "team" {
  key = "team"
}

data "fptcloud_tagging" "gpu_node" {
  key = "gpu-node"
}

resource "fptcloud_managed_kubernetes_engine_v1" "example" {
  vpc_id       = "your-vpc-id"
  cluster_name = "example-cluster"
  network_id   = "your-network-id"

  # Cluster tags. These propagate down to every worker pool automatically.
  tags = [
    data.fptcloud_tagging.environment.tags[0].id,
    data.fptcloud_tagging.team.tags[0].id,
  ]

  pools {
    name             = "worker-pool-1"
    storage_profile  = "your-storage-profile"
    worker_type      = "your-worker-type"
    worker_disk_size = 40
    scale_min        = 1
    scale_max        = 3

    # Extra tags for this pool. The cluster's tags need not be repeated here;
    # The effective set on this pool ends up as environment + team + gpu-node.
    pool_tags = [data.fptcloud_tagging.gpu_node.tags[0].id]
  }

  pools {
    name             = "worker-pool-2"
    storage_profile  = "your-storage-profile"
    worker_type      = "your-worker-type"
    worker_disk_size = 40
    scale_min        = 1
    scale_max        = 1

    # No pool_tags: this pool carries the cluster's tags and nothing else.
  }
}

```

### GPU Worker Pool

```hcl
data "fptcloud_vgpu" "vgpu" {
  vpc_id = data.fptcloud_vpc.vpc.id
  filter {
    key = "name"
    values = ["nvidia_a30"]
  }
}

resource "fptcloud_managed_kubernetes_engine_v1" "gpu_cluster" {
  vpc_id       = "your-vpc-id"
  cluster_name = "gpu-cluster"
  network_id   = "your-network-id"
  k8s_version  = "1.35.12"

  pools {
    name                  = "gpu-pool"
    storage_profile       = "Premium-SSD"
    worker_type           = "your-gpu-worker-type"
    worker_disk_size      = 40
    scale_min             = 1
    scale_max             = 3
    
    # GPU Configuration
    vgpu_id               = data.fptcloud_vgpu.vgpu.vgpus[0].id
    max_client            = 2
    gpu_sharing_client    = ""
    driver_installation_type = "pre-install"
    gpu_driver_version    = "latest"
    
    # Required KV labels for GPU pools
    kv = [
      {
        name  = "nvidia.com/mig.config"
        value = "None with Operator"
      },
      {
        name  = "worker.fptcloud/type"
        value = "gpu"
      }
    ]
  }
}
```

### With Hibernation Schedules

```hcl
resource "fptcloud_managed_kubernetes_engine_v1" "example_with_hibernation" {
  vpc_id       = "your-vpc-id"
  cluster_name = "example-cluster-with-hibernation"
  network_id   = "your-network-id"
  k8s_version  = "1.35.12"

  # Hibernation schedules configuration
  hibernation_schedules = [
    {
      start    = "0 23 * * 2,4"  # Every Tuesday and Thursday at 11 PM
      end      = "0 7 * * 2,4"   # Every Tuesday and Thursday at 7 AM
      location = "Asia/Bangkok"
    },
    {
      start    = "0 22 * * 6"    # Every Saturday at 10 PM
      end      = "0 8 * * 0"     # Every Sunday at 8 AM
      location = "Asia/Bangkok"
    }
  ]

  pools {
    name             = "worker-pool-1"
    storage_profile  = "your-storage-profile"
    worker_type      = "your-worker-type"
    worker_disk_size = 40
    scale_min        = 1
    scale_max        = 3
  }
}
```

### Configure Automatic Kubernetes Version Upgrades

Use a five-field cron expression (`minute hour day-of-month month day-of-week`)
and one of the timezones listed under `auto_upgrade_timezone`. For example,
`0 2 * * 0` means every Sunday at 02:00 in
the configured timezone.

```hcl
resource "fptcloud_managed_kubernetes_engine_v1" "example_with_auto_upgrade" {
  vpc_id       = "your-vpc-id"
  cluster_name = "example-cluster-with-auto-upgrade"
  network_id   = "your-network-id"

  # Allow M-FKE to perform version upgrades every Sunday at 02:00 (UTC+7).
  is_enable_auto_upgrade  = true
  auto_upgrade_expression = ["0 2 * * 0"]
  auto_upgrade_timezone   = "Asia/Saigon"

  pools {
    name             = "worker-pool-1"
    storage_profile  = "your-storage-profile"
    worker_type      = "your-worker-type"
    worker_disk_size = 40
    scale_min        = 1
    scale_max        = 3
  }
}
```

When auto-upgrade is disabled, set `is_enable_auto_upgrade = false` and remove
both `auto_upgrade_expression` and `auto_upgrade_timezone` from the resource
configuration:

```hcl
is_enable_auto_upgrade = false

# Do not configure auto_upgrade_expression or auto_upgrade_timezone.
```

Do not leave either scheduling field configured when auto-upgrade is disabled,
including with an empty list or an empty string.

### With Cluster Endpoint Access

```hcl
resource "fptcloud_managed_kubernetes_engine_v1" "example_with_endpoint_access" {
  vpc_id       = "your-vpc-id"
  cluster_name = "example-cluster-endpoint"
  network_id   = "your-network-id"
  k8s_version  = "1.35.12"
  purpose      = "private"

  # Cluster endpoint access configuration
  cluster_endpoint_access = {
    type       = "private" 
    allow_cidr = ["10.0.0.0/16", "172.16.0.0/16"]
  }

  pools {
    name             = "worker-pool-1"
    storage_profile  = "Premium-SSD"
    worker_type      = "your-worker-type"
    worker_disk_size = 40
    scale_min        = 1
    scale_max        = 3
  }
}
```

### Worker Pools on Several Subnets (OSP)

On OSP a cluster has a network list: the cluster `network_id` plus the subnets in
`additional_network_ids` (the **Edit Network** dialog of the portal). A worker pool can be
placed on any subnet of that list with its own `network_id`, for example to keep CI runner
nodes on a subnet of their own. The nodes take their IP from that subnet and the cluster
adds its CIDR to the node network.

```hcl
resource "fptcloud_managed_kubernetes_engine_v1" "example_multi_subnet" {
  vpc_id                 = "your-vpc-id"
  cluster_name           = "example-multi-subnet"
  network_id             = data.fptcloud_subnet.nodes.subnets[0].network_id # cluster network
  additional_network_ids = [data.fptcloud_subnet.ci.subnets[0].network_id]  # extra subnet

  pools {
    name             = "base"
    worker_base      = true
    storage_profile  = "Premium-SSD"
    worker_type      = "your-worker-type"
    worker_disk_size = 40
    scale_min        = 3
    scale_max        = 3
  }

  pools {
    name             = "ci"
    network_id       = data.fptcloud_subnet.ci.subnets[0].network_id
    storage_profile  = "Premium-SSD"
    worker_type      = "your-worker-type"
    worker_disk_size = 100
    scale_min        = 1
    scale_max        = 4
    taints           = [{ key = "workload", value = "ci", effect = "NoSchedule" }]
  }
}
```

Networks are added to the list before the worker pools are updated and removed after,
so one apply can add a subnet and a pool on it, or remove both. A pool cannot move to
another subnet: add a new pool on the new subnet and remove the old one.

### KV Labels and Taints Examples
```hcl
pools {
  # ... other pool configuration ...
  
  # KV labels for node identification and scheduling
  kv = [
    {
      name  = "environment"
      value = "production"
    },
    {
      name  = "zone"
      value = "us-east-1a"
    }
  ]
}

pools {
  # ... other pool configuration ...
  
  # Taints for workload isolation
  taints = [
    {
      key    = "dedicated"
      value  = "gpu-workloads"
      effect = "NoSchedule"
    },
    {
      key    = "spot-instance"
      value  = "true"
      effect = "PreferNoSchedule"
    }
  ]
}
```

### Complete Example with All Fields
```hcl
resource "fptcloud_managed_kubernetes_engine_v1" "complete_example" {
  # Required fields
  vpc_id       = data.fptcloud_vpc.vpc.id
  cluster_name = "complete-cluster-example"
  network_id   = data.fptcloud_subnet.subnet.id

  # Optional cluster configuration
  k8s_version     = "1.35.12"
  purpose         = "private"
  network_type    = "calico"
  network_overlay = "CrossSubnet"
  is_running      = true

  # Network configuration
  pod_network     = "100.96.0.0"
  pod_prefix      = "11"
  service_network = "100.64.0.0"
  service_prefix  = "13"
  k8s_max_pod     = 110

  # Edge Gateway configuration (for VMW operation clusters)
  edge_gateway_id     = "urn:vcloud:gateway:12345678-1234-1234-1234-123456789012"
  edge_gateway_name   = "my-edge-gateway"
  internal_subnet_lb  = "192.168.1.0/24" # VMW takes a CIDR; on OSP this is a subnet ID

  # Tags applied to the cluster itself, by tag ID.
  tags = ["e8d4391a-96ce-49ff-8a24-2eeacf13bb9d"]

  # Automatic Kubernetes version upgrade: every Sunday at 02:00 local time.
  is_enable_auto_upgrade  = true
  auto_upgrade_expression = ["0 2 * * 0"]  # Every Sunday at 2 AM
  auto_upgrade_timezone   = "Asia/Saigon"

  # Hibernation schedules
  hibernation_schedules = [
    {
      start    = "0 23 * * 1-5"  # Weekdays at 11 PM
      end      = "0 7 * * 1-5"   # Weekdays at 7 AM
      location = "Asia/Ho_Chi_Minh"
    },
    {
      start    = "0 22 * * 6"    # Saturday at 10 PM
      end      = "0 8 * * 0"     # Sunday at 8 AM
      location = "Asia/Ho_Chi_Minh"
    }
  ]

  # Cluster autoscaler configuration
  cluster_autoscaler = {
    is_enable_auto_scaling           = true
    scale_down_delay_after_add       = 3600
    scale_down_delay_after_delete    = 0
    scale_down_delay_after_failure   = 180
    scale_down_unneeded_time         = 1800
    scale_down_utilization_threshold = 0.5
    scan_interval                    = 10
    expander                        = "least-waste"
  }

  # Cluster endpoint access configuration
  cluster_endpoint_access = {
    type       = "private"
    allow_cidr = ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"]
  }

  # Base worker pool
  pools {
    name             = "base-pool"
    storage_profile  = "Premium-SSD"
    worker_type      = data.fptcloud_flavor.cpu_flavor.flavors[0].id
    worker_disk_size = 40
    scale_min        = 1
    scale_max        = 3
    worker_base      = true
    network_id       = data.fptcloud_subnet.subnet.id
    network_name     = data.fptcloud_subnet.subnet.name
    container_runtime = "containerd"
    is_enable_auto_repair = true
    pool_tags = ["tag_ID1", "tag_ID2"]

    # KV labels for base pool
    kv = [
      {
        name  = "environment"
        value = "production"
      },
      {
        name  = "role"
        value = "base"
      }
    ]

    # Note: Base pools cannot have taints (worker_base = true)
  }

  # GPU worker pool
  pools {
    name             = "gpu-pool"
    storage_profile  = "Premium-SSD"
    worker_type      = data.fptcloud_flavor.gpu_flavor.flavors[0].id
    worker_disk_size = 100
    scale_min        = 1
    scale_max        = 5
    worker_base      = false
    container_runtime = "containerd"
    is_enable_auto_repair = true

    # GPU configuration
    vgpu_id               = data.fptcloud_vgpu.vgpu.vgpus[0].id
    max_client            = 4
    gpu_sharing_client    = "timeSlicing"
    driver_installation_type = "pre-install"
    gpu_driver_version    = "default"

    # Required KV labels for GPU pools
    kv = [
      {
        name  = "nvidia.com/mig.config"
        value = "all-1g.6gb"
      },
      {
        name  = "worker.fptcloud/type"
        value = "gpu"
      }
    ]

    # Taints for GPU workloads
    taints = [
      {
        key    = "nvidia.com/gpu"
        value  = "true"
        effect = "NoSchedule"
      },
      {
        key    = "workload-type"
        value  = "gpu-intensive"
        effect = "NoSchedule"
      }
    ]
  }
}
```

## Schema

The following arguments are supported:

### Required Arguments

* `vpc_id` - (Required) VPC ID where the cluster will be created
* `cluster_name` - (Required) Name of the Kubernetes cluster
* `network_id` - (Required) Subnet ID for worker nodes

### Optional Arguments

#### Cluster Configuration
* `k8s_version` - (Optional) Kubernetes version, e.g. `"1.35.12"`. The supported versions differ by region and are read from the M-FKE API: a new cluster must use a version the region still offers for new clusters (on the portal, currently 1.33 to 1.37). Default: the version the region marks as default, shown in the plan
* `purpose` - (Optional) Cluster purpose. Must be `"public"` or `"private"`. Default: `"public"`
* `network_type` - (Optional) Container network interface type. Must be `"calico"` or `"cilium"`. Default: `"calico"`
* `network_overlay` - (Optional) Network overlay mode. Must be `"Always"` or `"CrossSubnet"`. Default: `"CrossSubnet"`
* `is_running` - (Optional) Whether the cluster is running (for hibernation control). Default: `true`

#### Network Configuration
* `pod_network` - (Optional) Pod network CIDR. Default: `"100.96.0.0"`
* `pod_prefix` - (Optional) Pod network prefix length. Default: `"11"`
* `service_network` - (Optional) Service network CIDR. Default: `"100.64.0.0"`
* `service_prefix` - (Optional) Service network prefix length. Default: `"13"`
* `k8s_max_pod` - (Optional) Maximum number of pods per node. Default: `110`

#### Edge Gateway Configuration (for VMW operation clusters)
* `edge_gateway_id` - (Require) Edge gateway ID in format `urn:vcloud:gateway:<uuid>`
* `edge_gateway_name` - (Optional) Edge gateway name

#### Internal Load Balancer Subnet
* `internal_subnet_lb` - (Optional) Subnet backing the cluster's internal load balancer. Supported on both platforms, but **the value means a different thing on each**:

| Platform | Value to provide | Example |
|----------|------------------|---------|
| VMW      | The subnet **CIDR** | `"192.168.1.0/24"` |
| OSP      | The subnet **ID** (UUID) | `"482baa43-6797-471f-adad-4eb3fcf81883"` |

On OSP, pass the subnet's ID, not its CIDR — the provider looks the subnet up to resolve its name, gateway, prefix length, and network type. Passing a CIDR there fails with `Subnet not found for internal_subnet_lb`. On VMW, pass the CIDR directly; a subnet ID is not accepted.

Changing this value on an existing cluster reconfigures the load balancer in place. It cannot be removed once set — clearing it fails with `internal_subnet_lb cannot be removed`; destroy the cluster instead.

```hcl
# VMW: subnet CIDR
resource "fptcloud_managed_kubernetes_engine_v1" "vmw_cluster" {
  # ... other configuration ...
  internal_subnet_lb = "192.168.1.0/24"
}

# OSP: subnet ID
resource "fptcloud_managed_kubernetes_engine_v1" "osp_cluster" {
  # ... other configuration ...
  internal_subnet_lb = "482baa43-6797-471f-adad-4eb3fcf81883"
}
```

#### Additional Networks (OSP)
* `additional_network_ids` - (Optional, OSP only) Set of subnet `network_id`s registered in the cluster network list besides `network_id`, so that worker pools can be placed on them (see [Worker Pools on Several Subnets](#worker-pools-on-several-subnets-osp)). Must not contain the cluster `network_id`. Can be changed in place. When omitted, Terraform reads the list from the platform and leaves it as it is. Changing the list takes several minutes: Terraform waits for the cluster to be reconciled before and after it changes the worker pools.

#### Tagging
* `tags` - (Optional) Set of tag IDs applied to the cluster. Resolve them by key with the `fptcloud_tagging` data source instead of hardcoding IDs — see [Tagging a Cluster](#tagging-a-cluster) above. The set is authoritative: applying a shorter one removes the tags left out, and an empty set (or omitting the argument) clears every tag. Tags can be changed in place without recreating the cluster.

Cluster tags propagate down to every worker pool, and only downwards: adding a tag here adds it to all pools, removing it here removes it from them, and a tag set on a pool never reaches the cluster.

A pool's `pool_tags` normally lists just that pool's *own* extra tags. The provider adds the cluster's tags to each pool when talking to the API and strips them back out when reading, so `pool_tags` stays exactly what you wrote even though the API reports the inherited ones as part of that pool.

Listing an inherited tag in `pool_tags` anyway is allowed: it is kept in state as written, and the pool's effective tags are the same either way, since the cluster propagates that tag down regardless. It only becomes visible if you later remove the tag from `tags` — the pool loses it too, because propagation is what put it there, and the next plan shows it being removed from `pool_tags` as well.
##### When import cluster with tags
On import there is no configuration to compare against, so a pool tag that the cluster also carries is read as inherited and left out of `pool_tags`. To import with a clean plan, either omit `pool_tags` on each pool or list only the tags the cluster does not carry — counter-intuitively, spelling out the inherited ones makes the import worse, since the first plan then asks to add them all back. That plan is harmless: applying it is a no-op on the platform and the state settles immediately.

Removing a tag from `tags` removes it from every pool as well, since propagation is what put it there. To tag one pool independently of the cluster, leave that tag out of `tags` and list it only in that pool.

Both `tags` and a pool's `pool_tags` are sets: order is not significant, and reordering them in the configuration produces no diff.

#### Auto Upgrade Configuration
* `is_enable_auto_upgrade` - (Optional) Allows the M-FKE service to perform automatic Kubernetes version upgrades during the configured maintenance schedules. Default: `false`. When set to `false`, remove both `auto_upgrade_expression` and `auto_upgrade_timezone` from the resource configuration.
* `auto_upgrade_expression` - (Optional) List of five-field cron expressions (`minute hour day-of-month month day-of-week`) defining when M-FKE may perform an automatic upgrade. Configure at least one expression only when auto-upgrade is enabled. Do not configure this argument when `is_enable_auto_upgrade` is `false`.
* `auto_upgrade_timezone` - (Optional) Timezone used to evaluate `auto_upgrade_expression`. Must be one of `UTC`, `Asia/Saigon`, `Asia/Singapore`, `Asia/Seoul`, `Asia/Qatar`, `America/New_York`, `Europe/London` or `Europe/Berlin`; other timezones fail at plan time. Default: `Asia/Saigon`. Configure this argument only when auto-upgrade is enabled. Do not configure it when `is_enable_auto_upgrade` is `false`.

The M-FKE service determines the target Kubernetes version; these fields only
control whether automatic upgrades are enabled and when they may run. All three
fields can be changed in place without recreating the cluster. They do not
start an immediate upgrade. To request a manual upgrade during
`terraform apply`, change `k8s_version`; downgrades are not allowed, and each
update can advance by at most one Kubernetes minor version. The target must be
a version the region lists; a version no longer offered for new clusters is
still accepted as the next step for an older cluster. A cluster on a version
the region no longer lists can still be updated as long as `k8s_version` is not
changed. If `k8s_version`
is kept in HCL while auto-upgrade is enabled, either keep it synchronized with
the actual version or use `lifecycle { ignore_changes = [k8s_version] }`.

#### Advanced Configuration
* `hibernation_schedules` - (Optional) List of hibernation schedules for the cluster
* `cluster_autoscaler` - (Optional) Cluster autoscaler configuration block
* `cluster_endpoint_access` - (Optional) Cluster endpoint access configuration

### Hibernation Schedules Block

The `hibernation_schedules` block supports the following:

* `start` - (Required) Cron expression for when hibernation should start
* `end` - (Required) Cron expression for when hibernation should end
* `location` - (Required) Timezone for the hibernation schedule (e.g., Asia/Bangkok)

### Cluster Autoscaler Block

The `cluster_autoscaler` block supports the following:

* `is_enable_auto_scaling` - (Optional) Enable cluster autoscaling. Default: `true`
* `scale_down_delay_after_add` - (Optional) Delay in seconds after adding a node before considering it for scale down. Default: `3600` (1 hour)
* `scale_down_delay_after_delete` - (Optional) Delay in seconds after deleting a node before considering scale down again. Default: `0`
* `scale_down_delay_after_failure` - (Optional) Delay in seconds after scale down failure before retrying. Default: `180` (3 minutes)
* `scale_down_unneeded_time` - (Optional) Time in seconds a node should be unneeded before being eligible for scale down. Default: `1800` (30 minutes)
* `scale_down_utilization_threshold` - (Optional) Node utilization threshold below which a node is considered for scale down (0.0-1.0). Default: `0.5` (50%)
* `scan_interval` - (Optional) Interval in seconds between autoscaler scans to evaluate scaling decisions. Default: `10`
* `expander` - (Optional) Autoscaler expander strategy. Must be one of: `"random"`, `"least-waste"`, `"most-pods"`, `"priority"`. Default: `"least-waste"`

### Cluster Endpoint Access Block

The `cluster_endpoint_access` block supports the following:

* `type` - (Optional) Type of cluster endpoint access. Must be one of: `"public"`, `"private"`, `"mixed"`. Default: `"public"`
* `allow_cidr` - (Optional) List of CIDR blocks allowed to access the cluster endpoint. Default: `["0.0.0.0/0"]`


### Pools Block

The `pools` block supports the following arguments. At least one pool is required:

#### Basic Configuration

**Required:**
* `name` - (Required) Pool name. Cannot be `"worker-new"` (reserved name)
* `storage_profile` - (Required) Storage profile for worker nodes (e.g., `"Premium-SSD"`, `"Standard-SSD"`)
* `worker_type` - (Required) Worker node flavor ID
* `worker_disk_size` - (Required) Worker disk size in GB. Minimum: `40`
* `scale_min` - (Required) Minimum number of nodes for autoscaling. Must be ≥ 1
* `scale_max` - (Required) Maximum number of nodes for autoscaling. Must be ≥ `scale_min`

**Optional:**
* `worker_base` - (Optional) Whether this is the base worker pool (required for cluster operation). Default: `false`
* `network_name` - (Optional) Subnet name. Computed from `network_id` if not specified
* `network_id` - (Optional) Subnet ID. Uses cluster's `network_id` if not specified. On OSP it must be the cluster `network_id` or one of `additional_network_ids`. A base pool (`worker_base = true`) must use the cluster `network_id`. It cannot be changed on an existing pool
* `container_runtime` - (Optional) Container runtime. Default: `"containerd"`
* `is_enable_auto_repair` - (Optional) Enable automatic node repair. Default: `true`
* `pool_tags` - (Optional) Set of tag IDs set on this worker pool alone, on top of the ones inherited from the cluster's `tags`. Inherited tags need not be listed here, though listing one is harmless. Resolve IDs with the `fptcloud_tagging` data source; see [Tagging a Cluster](#tagging-a-cluster) for an example and `tags` above for how propagation works.

**GPU Configuration (Optional):**
* `vgpu_id` - (Optional) Virtual GPU ID for GPU-enabled worker nodes
* `max_client` - (Optional) Maximum GPU sharing clients (2-48). Only validated when `vgpu_id` is set. Default: `0`
* `gpu_sharing_client` - (Optional) GPU sharing strategy: `""` or `"timeSlicing"`. Only validated when `vgpu_id` is set. Default: `""`
* `driver_installation_type` - (Optional) Driver installation method: `"pre-install"`. Only validated when `vgpu_id` is set. Default: `""`
* `gpu_driver_version` - (Optional) GPU driver version: `"default"` or `"latest"`. Only validated when `vgpu_id` is set. Default: `""`

**Labels and Taints:**
* `kv` - (Optional) Key-value labels for the pool (list of objects)
  - `name` - (Required) Label key
  - `value` - (Required) Label value
* `taints` - (Optional) Kubernetes taints for the pool (list of objects)
  - `key` - (Required) Taint key
  - `value` - (Required) Taint value
  - `effect` - (Required) Taint effect: `"NoSchedule"`, `"PreferNoSchedule"`, or `"NoExecute"`
  
#### GPU Configuration
The following GPU-related fields are available for all worker pools, but are only validated when `vgpu_id` is specified:

- **`vgpu_id`**: Virtual GPU ID for GPU-enabled worker nodes
- **`max_client`**: Maximum number of clients that can share the GPU (2-48)
- **`gpu_sharing_client`**: GPU sharing strategy (`""` or `"timeSlicing"`)
- **`driver_installation_type`**: Driver installation method (must be `"pre-install"`)
- **`gpu_driver_version`**: GPU driver version (`"default"` or `"latest"`)

**Note**: All GPU-related fields are only validated when `vgpu_id` is specified. For non-GPU pools, these fields can have any value and are not validated.

### Read-Only Arguments
* `id` - The ID of the cluster


## Validation Rules

The following validation rules are enforced for worker pools:

### GPU Configuration Validation
The following fields are only validated when `vgpu_id` is set (indicating a GPU pool). For non-GPU pools, these fields are not validated and can have any value:

- **`gpu_sharing_client`**: Must be either an empty string (`""`) or `"timeSlicing"`
- **`max_client`**: Must be between 2 and 48 (inclusive)
- **`driver_installation_type`**: Must be `"pre-install"`
- **`gpu_driver_version`**: Must be either `"default"` or `"latest"`
- **`nvidia.com/mig.config`**: One of: `"all-1g.6gb"`, `"all-2g.12gb"`, `"all-4g.24gb"`, ... (when `vgpu_id` is specified)

### Worker Pool Validation
- **`worker_disk_size`**: Must be at least 40GB
- **`scale_max`**: Must be greater than or equal to `scale_min`
- **`worker_base`**: If set to `true`, taints are not allowed
- **Duplicate names**: Pool names must be unique within a cluster

### Taint Validation
- **Taint effects**: Must be one of: `"NoSchedule"`, `"PreferNoSchedule"`, or `"NoExecute"`
- **Base worker pools**: Cannot have taints when `worker_base = true`

### Network Validation
- **Worker pool network (OSP)**: Each pool's `network_id` must be the cluster `network_id` or one of `additional_network_ids`; a pool with `worker_base = true` must use the cluster `network_id`; `additional_network_ids` must not contain the cluster `network_id`
- **Worker pool network change**: The `network_id` of an existing pool cannot be changed
- **Network overlay**: Must be either `"Always"` or `"CrossSubnet"`
- **Network type**: Must be either `"calico"` or `"cilium"`
- **Purpose**: Must be either `"public"` or `"private"`

### Kubernetes Version Validation
- **Supported versions**: `1.34.6`, `1.33.12`, `1.32.5`, `1.31.4`, `1.30.8`, `1.29.8`, `1.28.13`

### Cluster Autoscaler Validation
- **Expander strategies**: Must be one of: `"random"`, `"least-waste"`, `"most-pods"`, `"priority"` (case-insensitive)
- **Utilization threshold**: Must be between 0.0 and 1.0
- **Scan Interval**: Must be between 1 and 3600

### Cluster Endpoint Access Validation
- **Access types**: Must be one of: `"public"`, `"private"`, or `"mixed"`
- **CIDR format**: Must be valid CIDR notation (e.g., `"10.0.0.0/8"`)

## Error Handling

### Validation Errors
When validation rules are violated, Terraform will display descriptive error messages:

```hcl
# Example of validation error for max_client
Error: Invalid max_client
  max_client must be between 2 and 48 for pool 'gpu-test', got: 1

# Example of validation error for gpu_sharing_client
Error: Invalid gpu_sharing_client
  gpu_sharing_client 'invalid' in pool 'gpu-test' is not allowed. Must be one of: , timeSlicing
```
