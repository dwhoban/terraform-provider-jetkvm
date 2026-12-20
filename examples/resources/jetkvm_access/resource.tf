resource "jetkvm_access" "this" {
  extra_hostnames         = ["kvm01.example.lan"]
  session_timeout_minutes = 60
  local_loopback_only     = false
}
