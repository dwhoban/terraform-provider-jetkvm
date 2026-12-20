variable "tailscale_auth_key" {
  type      = string
  sensitive = true
}

resource "jetkvm_tailscale" "this" {
  enabled  = true
  auth_key = var.tailscale_auth_key
}
