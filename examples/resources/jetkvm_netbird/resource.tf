variable "netbird_setup_key" {
  type      = string
  sensitive = true
}

resource "jetkvm_netbird" "this" {
  enabled   = true
  setup_key = var.netbird_setup_key
}
