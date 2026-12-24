---
page_title: "Autoscale storage cho fptcloud_database: import và bật cho cluster cũ"
subcategory: ""
description: |-
  Hướng dẫn đưa cấu hình autoscale storage đã có trên portal vào Terraform (import), và bật autoscale storage cho cluster cũ chưa có.
---

# Autoscale storage cho `fptcloud_database`: import và bật cho cluster cũ

Hướng dẫn này dành cho cluster database **đã tồn tại** (tạo trước đây, hoặc tạo trên portal). Có hai tình huống:

| Tình huống | Portal đang có autoscale storage? | Làm gì |
| --- | --- | --- |
| [A](#a-cluster-cũ-đã-có-autoscale-storage-trên-portal-import) | Có | Khai báo đúng giá trị đó trong tfvars. Provider chỉ **ghi nhận vào state**, không gọi API ghi nào. |
| [B](#b-cluster-cũ-chưa-có-autoscale-storage-bật-mới) | Chưa | Thêm key vào tfvars. Provider **bật** autoscale storage trên portal. |

Chi tiết đầy đủ về các trường và quy tắc so sánh: xem [Autoscale](../resources/database.md#autoscale-vertical-scaling) trong tài liệu resource.

Chỉ những key bạn khai báo mới được provider xử lý. Trong hướng dẫn này ta chỉ khai báo `is_autoscaling`, `storage_threshold`, `storage_scale`, nên **autoscale compute (CPU/RAM) không bị động tới**.

## 0. Chuẩn bị

```bash
export FPTCLOUD_TOKEN="<token>"
export FPTCLOUD_REGION="saigon-02-vn"
export FPTCLOUD_API_URL="https://console-api.fptcloud.com/api"   # cần có hậu tố /api
```

Cần biết `vpc_id` và `cluster id` của database (xem trên portal hoặc trong `terraform state show`).

Kiểm tra portal đang cấu hình gì: trên portal vào cluster → **Vertical scaling**, hoặc gọi API:

```bash
curl -s -H "Authorization: Bearer $FPTCLOUD_TOKEN" \
  "$FPTCLOUD_API_URL/v1/xplat/database/monitoring/autoscaling/detail?cluster_id=<cluster-id>"
```

- `data` là `null` → portal **chưa** bật autoscale storage → làm theo tình huống B.
- `data` có `storage_threshold` và `storage_scale` → portal đã có → làm theo tình huống A, ghi lại hai giá trị này.

Lưu ý: dùng đúng `storage_threshold`/`storage_scale` mà portal trả về. Giá trị hợp lệ: `storage_threshold` 50–80 (bước 5), `storage_scale` 10–100 (bước 10).

## A. Cluster cũ đã có autoscale storage trên portal (import)

### A1. (Nếu cluster chưa nằm trong state) import resource

```bash
terraform import fptcloud_database.main <cluster-id>
```

Nếu resource đã có trong state thì bỏ qua bước này.

### A2. Viết resource khớp với portal

`node_cpu`, `node_ram`, `data_disk_size` phải bằng giá trị **hiện tại trên portal** (disk có thể đã được autoscale tăng lên so với lúc tạo). Sau đó thêm ba key:

```hcl
resource "fptcloud_database" "main" {
  # ... các trường hiện có, giữ nguyên ...
  node_cpu       = 4
  node_ram       = 10
  data_disk_size = 120      # = đúng giá trị đang có trên portal

  # Thêm mới
  is_autoscaling    = true
  storage_threshold = 80    # = giá trị portal đang có
  storage_scale     = 20    # = giá trị portal đang có
}
```

Đừng thêm `autoscale_flavor_list`, `cpu_threshold`, `ram_threshold`, `tracing_interval` nếu bạn chỉ muốn quản lý storage; thiếu bất kỳ key nào trong nhóm compute thì compute coi như không được Terraform quản lý và không bị chạm tới.

### A3. Plan

```bash
terraform plan
```

Kết quả mong đợi: một thay đổi **in-place** chỉ ghi nhận các key mới (và một số trường mà API không trả về, như mật khẩu/email bảo trì). Không có thay đổi `node_cpu`, `node_ram`, `data_disk_size`, và không có dòng `actual_*` nào đổi.

Nếu plan báo **lỗi** `data_disk_size` trên portal lớn hơn tfvars: sửa `data_disk_size` trong tfvars lên đúng giá trị trên portal (autoscale tắt thì Terraform không cho "kéo về" giá trị nhỏ hơn).

### A4. Apply

```bash
terraform apply
```

Log của provider có dòng:

```text
Storage autoscale is already on the portal as configured: imported
```

Nghĩa là provider thấy portal đã đúng như tfvars nên **không gọi API ghi, không resize**; chỉ cập nhật state. Chạy `terraform plan` lần nữa phải ra `No changes`.

Nếu giá trị trong tfvars **khác** portal, provider coi đó là yêu cầu thay đổi và cập nhật cấu hình autoscale storage trên portal theo tfvars. Muốn chỉ import, hãy chép đúng giá trị từ portal.

## B. Cluster cũ chưa có autoscale storage (bật mới)

### B1. Điều kiện

- Cluster đang chạy bình thường (đủ node, không đang resize).
- `data_disk_size` (và `node_cpu`, `node_ram`) trong tfvars bằng giá trị thật trên portal, nếu không plan sẽ báo lỗi/thay đổi trước khi bật autoscale.
- Chọn `storage_threshold` (50–80, bước 5): khi dung lượng dùng đạt ngưỡng này % thì portal tăng disk. Chọn `storage_scale` (10–100, bước 10): mỗi lần tăng thêm bấy nhiêu % disk.

### B2. Thêm key vào tfvars

```hcl
  is_autoscaling    = true
  storage_threshold = 75
  storage_scale     = 20
```

### B3. Plan và apply

```bash
terraform plan
terraform apply
```

Provider thực hiện theo thứ tự:

1. Đảm bảo alert thông báo `vertical_scaling` đã bật (portal yêu cầu, nếu không sẽ lỗi `130009`). Nếu chưa có, provider tạo/cập nhật dùng danh sách email hiện có hoặc `maintenance_email`.
2. Kích hoạt autoscaling cho cluster (`active-autoscaling`).
3. Tạo cấu hình autoscale storage (hoặc cập nhật nếu đã có bản ghi).

Kiểm tra lại trên portal (mục Vertical scaling) hoặc bằng lệnh `curl` ở bước 0: `storage_threshold`/`storage_scale` phải đúng như tfvars. `terraform plan` sau đó phải là `No changes`.

## Sau khi bật: disk tăng tự động thì sao?

Khi portal tự tăng disk, lần `plan` kế tiếp:

- `actual_data_disk_size` trong state được cập nhật theo portal.
- Nếu disk thực tế lớn hơn `data_disk_size` trong tfvars và autoscale đang bật: chỉ hiện **cảnh báo**, không lỗi, không thu nhỏ lại, không chặn các thay đổi khác. Bạn có thể sửa `data_disk_size` trong tfvars lên bằng giá trị thực tế khi tiện.
- Nếu bạn tăng `data_disk_size` trong tfvars lên trên giá trị thực tế, Terraform resize cho đến giá trị đó (tính từ giá trị thực tế).
- Terraform không hỗ trợ **giảm** disk/CPU/RAM; portal cũng không thu nhỏ disk.

## Tắt autoscale storage

Chỉ tắt storage, giữ nguyên phần còn lại: bỏ `storage_threshold` và `storage_scale` khỏi tfvars (nếu cả compute cũng không dùng thì bỏ luôn `is_autoscaling` hoặc đặt `false`). Trước khi tắt, `node_cpu`, `node_ram`, `data_disk_size` trong tfvars phải **bằng** giá trị thực tế trên portal (xem `actual_*` trong state), nếu không plan báo lỗi vì tắt autoscale rồi thì Terraform sẽ coi chênh lệch là cần xử lý.

## Xử lý sự cố

| Triệu chứng | Nguyên nhân / cách xử lý |
| --- | --- |
| Lỗi validate báo thiếu `storage_threshold` hoặc `storage_scale` | Cần khai báo cả hai hoặc không khai báo cái nào. |
| Lỗi validate: có key autoscale nhưng thiếu `is_autoscaling` | Thêm `is_autoscaling = true`. |
| Giá trị không hợp lệ | `storage_threshold` 50–80 bước 5; `storage_scale` 10–100 bước 10. |
| Lỗi `130009` khi bật | Alert `vertical_scaling` chưa bật. Provider tự xử lý; nếu vẫn lỗi, bật thông báo Vertical scaling trên portal rồi apply lại. |
| Plan báo lỗi disk portal lớn hơn tfvars | Autoscale đang tắt/chưa quản lý: đặt `data_disk_size` bằng giá trị thực tế (xem `actual_data_disk_size`). |
| Plan hiện thay đổi `autoscale_flavor_list` | Portal tự thêm flavor mới vào danh sách sau khi resize flavor; cập nhật danh sách trong tfvars cho khớp (chỉ xảy ra khi bạn quản lý compute). |
| `Cannot reduce ...` | Bạn đặt giá trị nhỏ hơn giá trị đã áp dụng/thực tế. Giảm kích thước không được hỗ trợ. |
| `terraform apply` không đổi gì sau import | Đúng kỳ vọng: import chỉ ghi vào state, không gọi API ghi. |
