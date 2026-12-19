---
page_title: "warpgate_target Resource - terraform-provider-warpgate"
subcategory: ""
description: |-
  Manages a target in Warpgate. A target represents a destination system that users can connect to.
---

# warpgate_target (Resource)

Manages a target in Warpgate. A target represents a destination system that users can connect to, such as an SSH server, HTTP service, or database. Targets define the connection details and authentication methods used to access the underlying service.

## Example Usage

### SSH Target

```hcl
resource "warpgate_target" "web_server" {
  name                        = "web-server"
  description                 = "Production web server"
  rate_limit_bytes_per_second = 1048576
  
  ssh_options {
    host     = "10.0.0.1"
    port     = 22
    username = "admin"

    # You must choose either password_auth or public_key_auth
    password_auth {
      password = "supersecret"
    }

    # OR
    # public_key_auth {}
  }
}
```

### SSH Target with a Certificate Signed by Vault or OpenBao

Warpgate 0.30 and later can authenticate to an SSH target with a certificate that the SSH secrets engine of a [`warpgate_secret_backend`](secret_backend) signs for each connection. The target trusts the CA (`TrustedUserCAKeys` in `sshd_config`) instead of listing Warpgate's client key in `authorized_keys`.

Each certificate is valid for 5 minutes, names only the target's `username` as principal, and carries the key ID `warpgate:<warpgate username>:<session id>`, which the target's sshd logs.

The signing role must set `allow_user_key_ids = true`: otherwise the server replaces the key ID, and Warpgate refuses a certificate that does not carry the one it asked for. Restrict `allowed_users` to the target usernames the role is meant for, and list the `mount/sign/role` path in the backend's `allowed_paths`.

```hcl
resource "warpgate_secret_backend" "openbao" {
  name          = "openbao"
  backend_type  = "openbao"
  address       = "https://bao.example.com:8200"
  allowed_paths = ["ssh-warpgate/sign/deploy"]

  approle_auth {
    role_id   = var.warpgate_role_id
    secret_id = var.warpgate_secret_id
  }
}

resource "warpgate_target" "app_server" {
  name = "app-server"

  ssh_options {
    host     = "10.0.0.2"
    port     = 22
    username = "deploy"

    certificate_auth {
      backend = warpgate_secret_backend.openbao.name
      mount   = "ssh-warpgate"
      role    = "deploy"
    }
  }
}
```

### HTTP Target

```hcl
resource "warpgate_target" "api_server" {
  name        = "api-server"
  description = "Internal API server"

  http_options {
    url = "https://api.internal.example.com"
    tls {
      mode   = "Required"
      verify = true
    }

    headers = {
      "X-API-Version" = "v1"
      "X-Custom-Header" = "custom-value"
    }

    external_host = "api.external.example.com"  # Optional
  }
}
```

### MySQL Target

```hcl
resource "warpgate_target" "mysql_db" {
  name        = "mysql-db"
  description = "Production MySQL database"

  mysql_options {
    host     = "db.example.com"
    port     = 3306
    username = "app_user"
    password = "dbpassword"
    tls {
      mode   = "Required"
      verify = true
    }

    # On AWS RDS, authenticate with the instance's IAM role instead:
    # iam_role_auth {}
  }
}
```

### PostgreSQL Target

```hcl
resource "warpgate_target" "postgres_db" {
  name        = "postgres-db"
  description = "Analytics PostgreSQL database"

  postgres_options {
    host                  = "analytics-db.example.com"
    port                  = 5432
    username              = "analyst"
    default_database_name = "app_db"
    protocol_version      = "3.0"
    password              = "dbpassword"
    tls {
      mode   = "Required"
      verify = true
    }
  }
}
```

### Kubernetes Target (Token Auth)

```hcl
resource "warpgate_target" "k8s_cluster" {
  name        = "k8s-cluster"
  description = "Production Kubernetes cluster"

  kubernetes_options {
    cluster_url = "https://k8s.example.com:6443"
    tls {
      mode   = "Required"
      verify = true
    }

    token_auth {
      token = "eyJhbGciOiJSUzI1NiIs..."
    }
  }
}
```

### Kubernetes Target (Certificate Auth)

```hcl
resource "warpgate_target" "k8s_cluster_cert" {
  name        = "k8s-cluster-cert"
  description = "Kubernetes cluster with certificate auth"

  kubernetes_options {
    cluster_url = "https://k8s.example.com:6443"
    tls {
      mode   = "Required"
      verify = true
    }

    certificate_auth {
      certificate = file("client.crt")
      private_key = file("client.key")
    }
  }
}
```

### RDP Target

```hcl
resource "warpgate_target" "windows_server" {
  name        = "windows-server"
  description = "Windows server via RDP"

  rdp_options {
    host         = "10.0.0.10"
    port         = 3389
    username     = "Administrator"
    password     = "supersecret"
    domain       = "CORP"
    verify_tls   = false
    tls_security = "Tls12"

    # Lossless compression when Warpgate and the server share a network;
    # interactive_logon shows the Windows sign-in screen instead of logging on.
    compression       = "remotefx"
    interactive_logon = false
  }
}
```

### VNC Target

```hcl
resource "warpgate_target" "vnc_desktop" {
  name = "vnc-desktop"

  vnc_options {
    host     = "10.0.0.11"
    port     = 5900
    password = "supersecret" # omit for a server without authentication
  }
}
```

### Target requiring administrator approval

```hcl
resource "warpgate_target" "prod_db" {
  name             = "prod-db"
  require_approval = true

  postgres_options {
    host     = "prod-db.internal"
    port     = 5432
    username = "admin"
    password = var.db_password
    tls {
      mode   = "Required"
      verify = true
    }
  }
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the target. Must be unique within the Warpgate instance.
* `description` - (Optional) A human-readable description of the target.
* `group_id` - (Optional) The ID of the target group this target is assigned to.
* `rate_limit_bytes_per_second` - (Optional) Bandwidth limit in bytes per second.
* `ticket_max_duration_seconds` - (Optional) Maximum ticket duration in seconds for this target.
* `ticket_requests_disabled` - (Optional) Whether ticket requests are disabled for this target.
* `ticket_require_approval` - (Optional) Whether ticket requests require manual approval.
* `ticket_max_uses` - (Optional) Maximum number of uses allowed per ticket.
* `require_approval` - (Optional) Hold every new session to this target until an administrator approves it. Default: `false`.

One of the following option blocks must be specified:

* `ssh_options` - (Optional) SSH target configuration block.
  * `host` - (Required) The SSH server hostname or IP address.
  * `port` - (Required) The SSH server port.
  * `username` - (Required) The SSH username.
  * `allow_insecure_algos` - (Optional) Allow insecure SSH algorithms. Default: `false`.
  * `jump_host` - (Optional) ID of another target to use as an SSH jump host.
  * `password_auth` - (Optional) Password authentication for SSH. Conflicts with the other auth blocks.
    * `password` - (Required) The password for SSH authentication.
  * `public_key_auth` - (Optional) Public key authentication for SSH. Conflicts with the other auth blocks.
    * `key_id` - (Optional) Specific stored client key ID (`warpgate_ssh_key.id`) to authenticate with. Omitted uses default keys.
  * `certificate_auth` - (Optional) Authenticate with a short-lived certificate signed by a secret backend's SSH secrets engine (Vault / OpenBao), see `warpgate_secret_backend`. Conflicts with the other auth blocks.
    * `backend` - (Required) Name of the secret backend (`warpgate_secret_backend.name`).
    * `mount` - (Optional) Mount of the SSH secrets engine. Default: `ssh`.
    * `role` - (Required) Signing role.
  * `iam_role_auth` - (Optional) AWS IAM Role authentication for SSH. Conflicts with the other auth blocks.

* `http_options` - (Optional) HTTP target configuration block.
  * `url` - (Required) The HTTP server URL.
  * `tls` - (Required) TLS configuration block.
    * `mode` - (Required) TLS mode. Valid values: `Disabled`, `Preferred`, `Required`.
    * `verify` - (Required) Verify TLS certificates.
  * `headers` - (Optional) HTTP headers to include in requests.
  * `external_host` - (Optional) External host for HTTP requests.

* `mysql_options` - (Optional) MySQL target configuration block.
  * `host` - (Required) The MySQL server hostname or IP address.
  * `port` - (Required) The MySQL server port.
  * `username` - (Required) The MySQL username.
  * `password` - (Optional) The MySQL password. Conflicts with `iam_role_auth`.
  * `iam_role_auth` - (Optional) Authenticate with the AWS IAM role Warpgate runs under (RDS IAM authentication) instead of a password. Conflicts with `password`.
  * `tls` - (Required) TLS configuration block.
    * `mode` - (Required) TLS mode. Valid values: `Disabled`, `Preferred`, `Required`.
    * `verify` - (Required) Verify TLS certificates.

* `postgres_options` - (Optional) PostgreSQL target configuration block.
  * `host` - (Required) The PostgreSQL server hostname or IP address.
  * `port` - (Required) The PostgreSQL server port.
  * `username` - (Required) The PostgreSQL username.
  * `default_database_name` - (Optional) The default PostgreSQL database name to connect to.
  * `protocol_version` - (Optional) The PostgreSQL protocol version to request. Valid values: `3.0`, `3.2`. Default: `3.2`.
  * `idle_timeout` - (Optional) Idle connection timeout as a duration string, e.g. `10m`.
  * `password` - (Optional) The PostgreSQL password. Conflicts with `iam_role_auth`.
  * `iam_role_auth` - (Optional) Authenticate with the AWS IAM role Warpgate runs under (RDS IAM authentication) instead of a password. Conflicts with `password`.
  * `tls` - (Required) TLS configuration block.
    * `mode` - (Required) TLS mode. Valid values: `Disabled`, `Preferred`, `Required`.
    * `verify` - (Required) Verify TLS certificates.

* `kubernetes_options` - (Optional) Kubernetes target configuration block.
  * `cluster_url` - (Required) The Kubernetes API server URL.
  * `tls` - (Required) TLS configuration block.
    * `mode` - (Required) TLS mode. Valid values: `Disabled`, `Preferred`, `Required`.
    * `verify` - (Required) Verify TLS certificates.
  * `token_auth` - (Optional) Bearer token authentication. Conflicts with `certificate_auth` and `iam_role_auth`.
    * `token` - (Required) The bearer token.
  * `certificate_auth` - (Optional) Client certificate authentication. Conflicts with `token_auth` and `iam_role_auth`.
    * `certificate` - (Required) The client certificate PEM.
    * `private_key` - (Required) The client private key PEM.
  * `iam_role_auth` - (Optional) Authenticate with the AWS IAM role Warpgate runs under (EKS) instead of a token or certificate. Conflicts with `token_auth` and `certificate_auth`.
  * `impersonation` - (Optional) What reaches the cluster as `Impersonate-*` headers. `Off` drops the ones the client sends, `AllowAll` forwards them, `WarpgateUsername` drops them and sets `Impersonate-User` to the Warpgate username. Default: `Off`.

* `rdp_options` - (Optional) RDP target configuration block.
  * `host` - (Required) The RDP server hostname or IP address.
  * `port` - (Optional) The RDP server port. Default: `3389`.
  * `username` - (Required) The RDP username.
  * `domain` - (Optional) The Windows domain for RDP authentication.
  * `kdc_url` - (Optional) Kerberos KDC (`tcp://dc:88`, `udp://dc:88`) or KDC proxy (`https://`) URL. When set, the logon uses Kerberos and falls back to NTLM, which accounts barred from NTLM (Protected Users) need. `host` must then be a name matching the target's `TERMSRV/` SPN, not an IP.
  * `password` - (Required) The password for RDP authentication.
  * `verify_tls` - (Optional) Verify the RDP server's TLS certificate. RDP servers commonly use self-signed certificates, hence the default. Default: `false`.
  * `tls_security` - (Optional) TLS security profile. Valid values: `Tls12`, `Tls12WithLegacyCiphers`, `Tls10Unsafe`. Default: `Tls12`.
  * `compression` - (Optional) Codec advertised to the RDP server. Valid values: `remotefx`, `lossless`, `graphics_pipeline`. Default: `remotefx`.
  * `interactive_logon` - (Optional) Show the target's own sign-in screen instead of logging on automatically. Default: `false`.

* `vnc_options` - (Optional) VNC target configuration block.
  * `host` - (Required) The VNC server hostname or IP address.
  * `port` - (Optional) The VNC server port. Default: `5900`.
  * `password` - (Optional) The VNC password. Omit for a server without authentication.

~> **Note** `require_approval` requires Warpgate 0.29.0 or newer; `certificate_auth`, `kdc_url` and `graphics_pipeline` compression 0.30.0; an `impersonation` other than `Off` 0.31.0. Other blocks and attributes have their own minimum versions: see the compatibility table in the [README](https://github.com/warp-tech/terraform-provider-warpgate#warpgate-compatibility).

## Attribute Reference

In addition to all arguments above, the following attributes are exported:

* `id` - The ID of the target.
* `allow_roles` - The list of roles allowed to access this target (computed from role assignments).

## Import

### Declarative Import Block (Terraform 1.5+ / OpenTofu 1.6+)

```hcl
import {
  to = warpgate_target.web_server
  id = "12345678-1234-1234-1234-123456789012"
}
```

### CLI Command (Terraform / OpenTofu)

```shell
# Using Terraform CLI
terraform import warpgate_target.web_server 12345678-1234-1234-1234-123456789012

# Using OpenTofu CLI
tofu import warpgate_target.web_server 12345678-1234-1234-1234-123456789012
```

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `name` (String) The name of the target

### Optional

- `description` (String) The description of the target
- `group_id` (String) Which target group this target is assigned to
- `http_options` (Block List, Max: 1) HTTP target options (see [below for nested schema](#nestedblock--http_options))
- `kubernetes_options` (Block List, Max: 1) Kubernetes target options (see [below for nested schema](#nestedblock--kubernetes_options))
- `mysql_options` (Block List, Max: 1) MySQL target options (see [below for nested schema](#nestedblock--mysql_options))
- `postgres_options` (Block List, Max: 1) PostgreSQL target options (see [below for nested schema](#nestedblock--postgres_options))
- `rate_limit_bytes_per_second` (Number) Bandwidth limit in bytes per second
- `rdp_options` (Block List, Max: 1) RDP target options (see [below for nested schema](#nestedblock--rdp_options))
- `require_approval` (Boolean) Hold new sessions to this target until an administrator approves them
- `ssh_options` (Block List, Max: 1) SSH target options (see [below for nested schema](#nestedblock--ssh_options))
- `ticket_max_duration_seconds` (Number) Maximum ticket duration in seconds for this target
- `ticket_max_uses` (Number) Maximum number of uses allowed per ticket
- `ticket_requests_disabled` (Boolean) Whether ticket requests are disabled for this target
- `ticket_require_approval` (Boolean) Whether ticket requests require manual approval
- `vnc_options` (Block List, Max: 1) VNC target options (see [below for nested schema](#nestedblock--vnc_options))

### Read-Only

- `allow_roles` (List of String) The list of roles allowed to access this target
- `id` (String) The ID of this resource.

<a id="nestedblock--http_options"></a>
### Nested Schema for `http_options`

Required:

- `tls` (Block List, Min: 1, Max: 1) TLS configuration (see [below for nested schema](#nestedblock--http_options--tls))
- `url` (String) The HTTP server URL

Optional:

- `external_host` (String) External host for HTTP requests
- `headers` (Map of String) HTTP headers to include in requests

<a id="nestedblock--http_options--tls"></a>
### Nested Schema for `http_options.tls`

Required:

- `mode` (String) TLS mode (Disabled, Preferred, Required)
- `verify` (Boolean) Verify TLS certificates



<a id="nestedblock--kubernetes_options"></a>
### Nested Schema for `kubernetes_options`

Required:

- `cluster_url` (String) The Kubernetes cluster URL
- `tls` (Block List, Min: 1, Max: 1) TLS configuration (see [below for nested schema](#nestedblock--kubernetes_options--tls))

Optional:

- `certificate_auth` (Block List, Max: 1) Certificate authentication for Kubernetes (see [below for nested schema](#nestedblock--kubernetes_options--certificate_auth))
- `iam_role_auth` (Block List, Max: 1) AWS IAM authentication (EKS) instead of a token or certificate (see [below for nested schema](#nestedblock--kubernetes_options--iam_role_auth))
- `impersonation` (String) What reaches the cluster as Impersonate-* headers: Off drops the client's, AllowAll forwards them, WarpgateUsername sets Impersonate-User to the Warpgate username
- `token_auth` (Block List, Max: 1) Token authentication for Kubernetes (see [below for nested schema](#nestedblock--kubernetes_options--token_auth))

<a id="nestedblock--kubernetes_options--tls"></a>
### Nested Schema for `kubernetes_options.tls`

Required:

- `mode` (String) TLS mode (Disabled, Preferred, Required)
- `verify` (Boolean) Verify TLS certificates


<a id="nestedblock--kubernetes_options--certificate_auth"></a>
### Nested Schema for `kubernetes_options.certificate_auth`

Required:

- `certificate` (String) The client certificate PEM
- `private_key` (String, Sensitive) The client private key PEM


<a id="nestedblock--kubernetes_options--iam_role_auth"></a>
### Nested Schema for `kubernetes_options.iam_role_auth`


<a id="nestedblock--kubernetes_options--token_auth"></a>
### Nested Schema for `kubernetes_options.token_auth`

Required:

- `token` (String, Sensitive) The bearer token for Kubernetes authentication



<a id="nestedblock--mysql_options"></a>
### Nested Schema for `mysql_options`

Required:

- `host` (String) The MySQL server hostname or IP address
- `port` (Number) The MySQL server port
- `tls` (Block List, Min: 1, Max: 1) TLS configuration (see [below for nested schema](#nestedblock--mysql_options--tls))
- `username` (String) The MySQL username

Optional:

- `iam_role_auth` (Block List, Max: 1) AWS IAM authentication instead of a password (see [below for nested schema](#nestedblock--mysql_options--iam_role_auth))
- `password` (String, Sensitive) The MySQL password

<a id="nestedblock--mysql_options--tls"></a>
### Nested Schema for `mysql_options.tls`

Required:

- `mode` (String) TLS mode (Disabled, Preferred, Required)
- `verify` (Boolean) Verify TLS certificates


<a id="nestedblock--mysql_options--iam_role_auth"></a>
### Nested Schema for `mysql_options.iam_role_auth`



<a id="nestedblock--postgres_options"></a>
### Nested Schema for `postgres_options`

Required:

- `host` (String) The PostgreSQL server hostname or IP address
- `port` (Number) The PostgreSQL server port
- `tls` (Block List, Min: 1, Max: 1) TLS configuration (see [below for nested schema](#nestedblock--postgres_options--tls))
- `username` (String) The PostgreSQL username

Optional:

- `default_database_name` (String) The default PostgreSQL database name to connect to
- `iam_role_auth` (Block List, Max: 1) AWS IAM authentication instead of a password (see [below for nested schema](#nestedblock--postgres_options--iam_role_auth))
- `idle_timeout` (String) Idle connection timeout as a duration string, e.g. 10m
- `password` (String, Sensitive) The PostgreSQL password
- `protocol_version` (String) The PostgreSQL protocol version to request. Valid values: 3.0, 3.2

<a id="nestedblock--postgres_options--tls"></a>
### Nested Schema for `postgres_options.tls`

Required:

- `mode` (String) TLS mode (Disabled, Preferred, Required)
- `verify` (Boolean) Verify TLS certificates


<a id="nestedblock--postgres_options--iam_role_auth"></a>
### Nested Schema for `postgres_options.iam_role_auth`



<a id="nestedblock--rdp_options"></a>
### Nested Schema for `rdp_options`

Required:

- `host` (String) The RDP server hostname or IP address
- `password` (String, Sensitive) The password for RDP authentication
- `username` (String) The RDP username

Optional:

- `compression` (String) Codec advertised to the RDP server: remotefx, lossless when Warpgate and the target share a network, or graphics_pipeline
- `domain` (String) The RDP authentication domain (Windows domain)
- `interactive_logon` (Boolean) Show the target's own sign-in screen instead of logging on automatically
- `kdc_url` (String) Kerberos KDC (tcp://dc:88, udp://dc:88) or KDC proxy (https://) URL. When set, the logon uses Kerberos, falling back to NTLM; host must then be a name matching the target's TERMSRV/ SPN
- `port` (Number) The RDP server port
- `tls_security` (String) TLS security profile for the RDP connection: Tls12, Tls12WithLegacyCiphers, Tls10Unsafe
- `verify_tls` (Boolean) Verify the RDP server's TLS certificate


<a id="nestedblock--ssh_options"></a>
### Nested Schema for `ssh_options`

Required:

- `host` (String) The SSH server hostname or IP address
- `port` (Number) The SSH server port
- `username` (String) The SSH username

Optional:

- `allow_insecure_algos` (Boolean) Allow insecure SSH algorithms
- `certificate_auth` (Block List, Max: 1) Authentication with a short-lived certificate signed by a secret backend's SSH secrets engine (see [below for nested schema](#nestedblock--ssh_options--certificate_auth))
- `iam_role_auth` (Block List, Max: 1) IAM Role authentication for SSH (see [below for nested schema](#nestedblock--ssh_options--iam_role_auth))
- `jump_host` (String) ID of another target to use as an SSH jump host
- `password_auth` (Block List, Max: 1) Password authentication for SSH (see [below for nested schema](#nestedblock--ssh_options--password_auth))
- `public_key_auth` (Block List, Max: 1) Public key authentication for SSH (see [below for nested schema](#nestedblock--ssh_options--public_key_auth))

<a id="nestedblock--ssh_options--certificate_auth"></a>
### Nested Schema for `ssh_options.certificate_auth`

Required:

- `backend` (String) Name of the secret backend that signs the certificate
- `role` (String) Signing role

Optional:

- `mount` (String) Mount of the SSH secrets engine


<a id="nestedblock--ssh_options--iam_role_auth"></a>
### Nested Schema for `ssh_options.iam_role_auth`


<a id="nestedblock--ssh_options--password_auth"></a>
### Nested Schema for `ssh_options.password_auth`

Required:

- `password` (String, Sensitive) The password for SSH authentication


<a id="nestedblock--ssh_options--public_key_auth"></a>
### Nested Schema for `ssh_options.public_key_auth`

Optional:

- `key_id` (String) Specific stored client key ID to authenticate with. If omitted, default keys are used.



<a id="nestedblock--vnc_options"></a>
### Nested Schema for `vnc_options`

Required:

- `host` (String) The VNC server hostname or IP address

Optional:

- `password` (String, Sensitive) The VNC password; omit for a server without authentication
- `port` (Number) The VNC server port
