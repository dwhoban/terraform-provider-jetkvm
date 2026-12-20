# Only the attributes set here are managed. The others keep their values.
resource "jetkvm_network_settings" "this" {
  hostname  = "kvm01"
  domain    = "example.lan"
  mdns_mode = "auto"

  time_sync_mode     = "custom"
  time_sync_ordering = ["ntp_user_provided", "ntp", "http"]
  time_sync_ntp_servers = [
    "time.cloudflare.com",
  ]
}
