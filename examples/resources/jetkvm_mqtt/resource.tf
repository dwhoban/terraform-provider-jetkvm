variable "mqtt_password" {
  type      = string
  sensitive = true
}

resource "jetkvm_mqtt" "this" {
  enabled             = true
  broker              = "mqtt.example.lan"
  port                = 8883
  use_tls             = true
  username            = "jetkvm"
  password            = var.mqtt_password
  enable_ha_discovery = true
}
