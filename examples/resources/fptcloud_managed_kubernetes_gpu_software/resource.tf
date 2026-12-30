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
