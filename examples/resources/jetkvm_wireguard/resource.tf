variable "wireguard_private_key" {
  type      = string
  sensitive = true
}

resource "jetkvm_wireguard" "this" {
  enabled     = true
  private_key = var.wireguard_private_key
  addresses   = ["10.8.0.5/24"]

  peers = [
    {
      name                 = "vpn"
      public_key           = "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg="
      endpoint             = "vpn.example.com:51820"
      allowed_ips          = ["10.8.0.0/24"]
      persistent_keepalive = 25
    },
  ]
}
