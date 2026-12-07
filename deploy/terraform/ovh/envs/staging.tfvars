# Staging (plan Task 2.4). Placeholders until the OVHcloud project exists.
env                  = "staging"
service_name         = "[OVH PROJECT ID]"
region               = "GRA11"
admin_ssh_public_key = "[OPERATOR SSH PUBLIC KEY]"
vm_flavor            = "b3-8"
vms                  = { app1 = "10.10.0.11", app2 = "10.10.0.12" }
vlan_id              = 10
db_plan              = "discovery" # the user, 2026-10-31: staging discovery (1 node, 2 days), prod production (2 nodes, 14 days)
db_flavor            = "b3-8"
