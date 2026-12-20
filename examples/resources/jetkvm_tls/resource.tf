resource "jetkvm_tls" "this" {
  mode        = "custom"
  certificate = file("${path.module}/kvm01.crt")
  private_key = file("${path.module}/kvm01.key")
}
