---
page_title: "fptcloud_managed_kubernetes_gpu_software Resource - terraform-provider-fptcloud"
subcategory: ""
description: |-
  Installs the GPU Operator on a Managed FKE cluster that has a GPU worker pool.
---

# fptcloud_managed_kubernetes_gpu_software (Resource)

Installs the GPU Operator on a Managed FKE cluster that already has a GPU worker pool, and optionally sets GPU sharing per worker group. Destroying the resource removes the operator.

## Example Usage

```terraform
resource "fptcloud_managed_kubernetes_gpu_software" "example" {
  vpc_id               = fptcloud_managed_kubernetes_engine_v1.example.vpc_id
  cluster_name         = fptcloud_managed_kubernetes_engine_v1.example.id
  k8s_version          = fptcloud_managed_kubernetes_engine_v1.example.k8s_version
  gpu_operator_version = "v25.10.1"

  gpu_sharing = {
    "gpu-pool" = {
      sharing_client_type = "TIMESLICING"
      max_client          = 4
    }
  }
}
```

## Schema

### Required

- `vpc_id` (String) VPC ID. Changing it replaces the resource.
- `cluster_name` (String) Full cluster name, the `id` of `fptcloud_managed_kubernetes_engine_v1`. Changing it replaces the resource.
- `k8s_version` (String) Kubernetes version of the cluster.
- `gpu_operator_version` (String) GPU Operator version.

### Optional

- `mig_strategy` (String) `SINGLE` (default) or `MIXED`.
- `gpu_sharing` (Map) Keyed by worker group name: `sharing_client_type` (`TIMESLICING` or `MPS`) and `max_client` (2 to 48).

### Read-Only

- `id` (String) Cluster name.

## Import

```shell
terraform import fptcloud_managed_kubernetes_gpu_software.example <vpc_id>/<cluster_name>/<k8s_version>
```
