data "bunnynet_storage_zone" "example" {
  name = "example-zone"
}

output "storage_hostname" {
  value = data.bunnynet_storage_zone.example.hostname
}
