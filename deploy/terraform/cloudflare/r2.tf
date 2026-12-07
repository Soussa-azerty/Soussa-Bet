# R2 buckets in the EU jurisdiction (fixed at creation; S3 endpoint https://<account>.eu.r2.cloudflarestorage.com).
resource "cloudflare_r2_bucket" "uploads" {
  for_each     = var.environments
  account_id   = var.account_id
  name         = "uploads-${each.key}"
  jurisdiction = "eu"
}

resource "cloudflare_r2_bucket" "backups" {
  for_each     = var.environments
  account_id   = var.account_id
  name         = "backups-${each.key}"
  jurisdiction = "eu"
}

# Browsers PUT proof-of-address files straight to presigned URLs (Task 7.4).
resource "cloudflare_r2_bucket_cors" "uploads" {
  for_each     = var.environments
  account_id   = var.account_id
  bucket_name  = cloudflare_r2_bucket.uploads[each.key].name
  jurisdiction = "eu"
  rules = [{
    allowed         = { methods = ["PUT"], origins = ["https://${local.hosts[each.key].player}"], headers = ["content-type"] }
    max_age_seconds = 3600
  }]
}

resource "cloudflare_r2_bucket_lifecycle" "uploads" {
  for_each     = var.environments
  account_id   = var.account_id
  bucket_name  = cloudflare_r2_bucket.uploads[each.key].name
  jurisdiction = "eu"
  # One lifecycle document per bucket: every rule for uploads goes in this list.
  rules = [{
    id                        = "delete-rejected-after-30-days"
    enabled                   = true
    conditions                = { prefix = "rejected/" }
    delete_objects_transition = { condition = { type = "Age", max_age = 30 * 86400 } }
    }, {
    # The upload check copies a submitted file to review/<id> and deletes it from verif/ within seconds, so what is
    # left after a day was never submitted (or the check was down a day: it is then rejected as fileMissing).
    id                        = "delete-unsubmitted-after-1-day"
    enabled                   = true
    conditions                = { prefix = "verif/" }
    delete_objects_transition = { condition = { type = "Age", max_age = 86400 } }
  }]
}

resource "cloudflare_r2_bucket_lifecycle" "backups" {
  for_each     = var.environments
  account_id   = var.account_id
  bucket_name  = cloudflare_r2_bucket.backups[each.key].name
  jurisdiction = "eu"
  rules = [{
    id                        = "delete-after-90-days"
    enabled                   = true
    conditions                = { prefix = "" }
    delete_objects_transition = { condition = { type = "Age", max_age = 90 * 86400 } }
  }]
}
