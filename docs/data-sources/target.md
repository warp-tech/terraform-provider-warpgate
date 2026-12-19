---
page_title: "warpgate_target Data Source - terraform-provider-warpgate"
subcategory: ""
description: |-
  Retrieves information about a specific target in Warpgate.
---

# warpgate_target (Data Source)

Retrieves information about a specific target in Warpgate. This data source allows you to fetch details about an existing target, including its connectivity options and available roles.

## Example Usage

```hcl
data "warpgate_target" "web_server" {
  id = "12345678-1234-1234-1234-123456789012"
  // optionally
  // name = "webserver"
}

output "target_name" {
  value = data.warpgate_target.web_server.name
}

output "allowed_roles" {
  value = data.warpgate_target.web_server.allow_roles
}

# Use the data source to reference an existing target
resource "warpgate_target_role" "developers_web_access" {
  target_id = data.warpgate_target.web_server.id
  role_id   = warpgate_role.developers.id
}
```

## Accessing Target Options

You can inspect the configuration of a target based on its type. Only one of the option blocks will be populated.

```hcl
locals {
  # Determine target type
  is_ssh        = length(data.warpgate_target.server.ssh_options) > 0
  is_http       = length(data.warpgate_target.server.http_options) > 0
  is_mysql      = length(data.warpgate_target.server.mysql_options) > 0
  is_postgres   = length(data.warpgate_target.server.postgres_options) > 0
  is_kubernetes = length(data.warpgate_target.server.kubernetes_options) > 0
  is_rdp        = length(data.warpgate_target.server.rdp_options) > 0
  is_vnc        = length(data.warpgate_target.server.vnc_options) > 0

  # Safely access target details
  host = local.is_ssh ? data.warpgate_target.server.ssh_options[0].host :
         local.is_http ? "<HTTP target>" :
         local.is_mysql ? data.warpgate_target.server.mysql_options[0].host :
         local.is_postgres ? data.warpgate_target.server.postgres_options[0].host :
         local.is_kubernetes ? data.warpgate_target.server.kubernetes_options[0].cluster_url :
         local.is_rdp ? data.warpgate_target.server.rdp_options[0].host :
         local.is_vnc ? data.warpgate_target.server.vnc_options[0].host :
         "unknown"
}

output "target_type" {
  value = local.is_ssh ? "SSH" :
          local.is_http ? "HTTP" :
          local.is_mysql ? "MySQL" :
          local.is_postgres ? "PostgreSQL" :
          local.is_kubernetes ? "Kubernetes" :
          local.is_rdp ? "RDP" :
          local.is_vnc ? "VNC" :
          "unknown"
}

output "target_host" {
  value = local.host
}
```

## Argument Reference

The following arguments are supported:

- `id` - The ID of the target to look up.
- `name` - The name of the target to look up.

Either `id` or `name` should be specified.

## Attribute Reference

In addition to the arguments listed above, the following attributes are exported:

- `name` - The name of the target.
- `description` - The description of the target.
- `group_id` - The ID of the target group this target is assigned to.
- `rate_limit_bytes_per_second` - Bandwidth limit in bytes per second.
- `allow_roles` - The list of roles allowed to access this target.
- `managed_by` - Provider that owns the target: `GitOps` for one a GitOps sync created, empty for one created by hand.

Based on the target type, one of the following option blocks will be populated:

- `ssh_options` - Configuration for SSH targets.
  - `host` - The SSH server hostname or IP address.
  - `port` - The SSH server port.
  - `username` - The SSH username.
  - `allow_insecure_algos` - Whether insecure SSH algorithms are allowed.
  - `password_auth` - Password authentication configuration (if applicable).
    - `password` - The password for SSH authentication.
  - `public_key_auth` - Public key authentication configuration (if applicable).

- `http_options` - Configuration for HTTP targets.
  - `url` - The HTTP server URL.
  - `tls` - TLS configuration.
    - `mode` - TLS mode (Disabled, Preferred, Required).
    - `verify` - Whether TLS certificates are verified.
  - `headers` - HTTP headers included in requests.
  - `external_host` - External host for HTTP requests.

- `mysql_options` - Configuration for MySQL targets.
  - `host` - The MySQL server hostname or IP address.
  - `port` - The MySQL server port.
  - `username` - The MySQL username.
  - `password` - The MySQL password.
  - `tls` - TLS configuration.
    - `mode` - TLS mode (Disabled, Preferred, Required).
    - `verify` - Whether TLS certificates are verified.

- `postgres_options` - Configuration for PostgreSQL targets.
  - `host` - The PostgreSQL server hostname or IP address.
  - `port` - The PostgreSQL server port.
  - `username` - The PostgreSQL username.
  - `default_database_name` - The default PostgreSQL database name to connect to.
  - `protocol_version` - The PostgreSQL protocol version requested by the target.
  - `idle_timeout` - Idle connection timeout as a duration string.
  - `password` - The PostgreSQL password.
  - `tls` - TLS configuration.
    - `mode` - TLS mode (Disabled, Preferred, Required).
    - `verify` - Whether TLS certificates are verified.

- `kubernetes_options` - Configuration for Kubernetes targets.
  - `cluster_url` - The Kubernetes cluster URL.
  - `tls` - TLS configuration.
    - `mode` - TLS mode (Disabled, Preferred, Required).
    - `verify` - Whether TLS certificates are verified.
  - `token_auth` - Token authentication configuration (if applicable).
    - `token` - The bearer token for Kubernetes authentication.
  - `certificate_auth` - Certificate authentication configuration (if applicable).
    - `certificate` - The client certificate PEM.
    - `private_key` - The client private key PEM.
  - `iam_role_auth` - Present when the target authenticates with the AWS IAM role Warpgate runs under.

- `rdp_options` - Configuration for RDP targets.
  - `host` - The RDP server hostname or IP address.
  - `port` - The RDP server port.
  - `username` - The RDP username.
  - `domain` - The Windows domain used for authentication.
  - `password` - The password for RDP authentication.
  - `verify_tls` - Whether the RDP server's TLS certificate is verified.
  - `tls_security` - The TLS security profile (Tls12, Tls12WithLegacyCiphers, Tls10Unsafe).

- `vnc_options` - Configuration for VNC targets.
  - `host` - The VNC server hostname or IP address.
  - `port` - The VNC server port.
  - `password` - The VNC password, empty for a server without authentication.

<!-- schema generated by tfplugindocs -->
## Schema

### Optional

- `id` (String) The ID of the role
- `name` (String) The name of the role

### Read-Only

- `allow_roles` (List of String) The list of roles allowed to access this target
- `description` (String) The description of the target
- `group_id` (String) Which target group this target is assigned to
- `http_options` (List of Object) HTTP target options (see [below for nested schema](#nestedatt--http_options))
- `kubernetes_options` (List of Object) Kubernetes target options (see [below for nested schema](#nestedatt--kubernetes_options))
- `managed_by` (String) Provider that owns the object, such as `GitOps`, or empty when it was created by hand. Warpgate refuses changes to an owned object until an admin releases it (Warpgate 0.31+).
- `mysql_options` (List of Object) MySQL target options (see [below for nested schema](#nestedatt--mysql_options))
- `postgres_options` (List of Object) PostgreSQL target options (see [below for nested schema](#nestedatt--postgres_options))
- `rate_limit_bytes_per_second` (Number) Bandwidth limit in bytes per second
- `rdp_options` (List of Object) RDP target options (see [below for nested schema](#nestedatt--rdp_options))
- `require_approval` (Boolean) Whether new sessions are held until an administrator approves them
- `ssh_options` (List of Object) SSH target options (see [below for nested schema](#nestedatt--ssh_options))
- `ticket_max_duration_seconds` (Number) Maximum ticket duration in seconds for this target
- `ticket_max_uses` (Number) Maximum number of uses allowed per ticket
- `ticket_requests_disabled` (Boolean) Whether ticket requests are disabled for this target
- `ticket_require_approval` (Boolean) Whether ticket requests require manual approval
- `vnc_options` (List of Object) VNC target options (see [below for nested schema](#nestedatt--vnc_options))

<a id="nestedatt--http_options"></a>
### Nested Schema for `http_options`

Read-Only:

- `external_host` (String)
- `headers` (Map of String)
- `tls` (List of Object) (see [below for nested schema](#nestedobjatt--http_options--tls))
- `url` (String)

<a id="nestedobjatt--http_options--tls"></a>
### Nested Schema for `http_options.tls`

Read-Only:

- `mode` (String)
- `verify` (Boolean)



<a id="nestedatt--kubernetes_options"></a>
### Nested Schema for `kubernetes_options`

Read-Only:

- `certificate_auth` (List of Object) (see [below for nested schema](#nestedobjatt--kubernetes_options--certificate_auth))
- `cluster_url` (String)
- `iam_role_auth` (List of Object) (see [below for nested schema](#nestedobjatt--kubernetes_options--iam_role_auth))
- `impersonation` (String)
- `tls` (List of Object) (see [below for nested schema](#nestedobjatt--kubernetes_options--tls))
- `token_auth` (List of Object) (see [below for nested schema](#nestedobjatt--kubernetes_options--token_auth))

<a id="nestedobjatt--kubernetes_options--certificate_auth"></a>
### Nested Schema for `kubernetes_options.certificate_auth`

Read-Only:

- `certificate` (String)
- `private_key` (String)


<a id="nestedobjatt--kubernetes_options--iam_role_auth"></a>
### Nested Schema for `kubernetes_options.iam_role_auth`

Read-Only:



<a id="nestedobjatt--kubernetes_options--tls"></a>
### Nested Schema for `kubernetes_options.tls`

Read-Only:

- `mode` (String)
- `verify` (Boolean)


<a id="nestedobjatt--kubernetes_options--token_auth"></a>
### Nested Schema for `kubernetes_options.token_auth`

Read-Only:

- `token` (String)



<a id="nestedatt--mysql_options"></a>
### Nested Schema for `mysql_options`

Read-Only:

- `host` (String)
- `iam_role_auth` (List of Object) (see [below for nested schema](#nestedobjatt--mysql_options--iam_role_auth))
- `password` (String)
- `port` (Number)
- `tls` (List of Object) (see [below for nested schema](#nestedobjatt--mysql_options--tls))
- `username` (String)

<a id="nestedobjatt--mysql_options--iam_role_auth"></a>
### Nested Schema for `mysql_options.iam_role_auth`

Read-Only:



<a id="nestedobjatt--mysql_options--tls"></a>
### Nested Schema for `mysql_options.tls`

Read-Only:

- `mode` (String)
- `verify` (Boolean)



<a id="nestedatt--postgres_options"></a>
### Nested Schema for `postgres_options`

Read-Only:

- `default_database_name` (String)
- `host` (String)
- `iam_role_auth` (List of Object) (see [below for nested schema](#nestedobjatt--postgres_options--iam_role_auth))
- `idle_timeout` (String)
- `password` (String)
- `port` (Number)
- `protocol_version` (String)
- `tls` (List of Object) (see [below for nested schema](#nestedobjatt--postgres_options--tls))
- `username` (String)

<a id="nestedobjatt--postgres_options--iam_role_auth"></a>
### Nested Schema for `postgres_options.iam_role_auth`

Read-Only:



<a id="nestedobjatt--postgres_options--tls"></a>
### Nested Schema for `postgres_options.tls`

Read-Only:

- `mode` (String)
- `verify` (Boolean)



<a id="nestedatt--rdp_options"></a>
### Nested Schema for `rdp_options`

Read-Only:

- `compression` (String)
- `domain` (String)
- `host` (String)
- `interactive_logon` (Boolean)
- `kdc_url` (String)
- `password` (String)
- `port` (Number)
- `tls_security` (String)
- `username` (String)
- `verify_tls` (Boolean)


<a id="nestedatt--ssh_options"></a>
### Nested Schema for `ssh_options`

Read-Only:

- `allow_insecure_algos` (Boolean)
- `certificate_auth` (List of Object) (see [below for nested schema](#nestedobjatt--ssh_options--certificate_auth))
- `host` (String)
- `iam_role_auth` (List of Object) (see [below for nested schema](#nestedobjatt--ssh_options--iam_role_auth))
- `jump_host` (String)
- `password_auth` (List of Object) (see [below for nested schema](#nestedobjatt--ssh_options--password_auth))
- `port` (Number)
- `public_key_auth` (List of Object) (see [below for nested schema](#nestedobjatt--ssh_options--public_key_auth))
- `username` (String)

<a id="nestedobjatt--ssh_options--certificate_auth"></a>
### Nested Schema for `ssh_options.certificate_auth`

Read-Only:

- `backend` (String)
- `mount` (String)
- `role` (String)


<a id="nestedobjatt--ssh_options--iam_role_auth"></a>
### Nested Schema for `ssh_options.iam_role_auth`

Read-Only:



<a id="nestedobjatt--ssh_options--password_auth"></a>
### Nested Schema for `ssh_options.password_auth`

Read-Only:

- `password` (String)


<a id="nestedobjatt--ssh_options--public_key_auth"></a>
### Nested Schema for `ssh_options.public_key_auth`

Read-Only:

- `key_id` (String)



<a id="nestedatt--vnc_options"></a>
### Nested Schema for `vnc_options`

Read-Only:

- `host` (String)
- `password` (String)
- `port` (Number)
