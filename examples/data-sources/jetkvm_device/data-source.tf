data "jetkvm_device" "this" {}

output "firmware" {
  value = data.jetkvm_device.this.app_version
}
