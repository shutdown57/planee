# Run Planee offline

One bundle installs Planee and updates it. The server needs Ubuntu 24.04 on 64-bit Intel or AMD, and no internet access. On another system, install Docker with the Compose plugin first.

## Build the bundle

On your development machine, with Docker and internet access:

```sh
make bundle
```

This creates `dist/planee-VERSION.tar` and `dist/planee-VERSION.tar.sha256`. The bundle contains no passwords. It is built from your working tree, and its version ends in `-dirty` when you have uncommitted changes. Copy both files to the server with `scp` or a USB drive.

## Install

On the server, use the IPv4 address or the domain name people will open:

```sh
sha256sum --check planee-VERSION.tar.sha256
tar -xf planee-VERSION.tar
cd planee-VERSION
sudo ./planee.sh deploy 192.0.2.10
sudo planee admin bootstrap -workspace "My team" -owner me@example.com
```

Open the printed link to create the first account. Allow TCP port 443 and TCP port 80, which redirects to HTTPS, in any firewall in front of the server. Docker publishes these ports even when `ufw` blocks them.

**Proxmox LXC:** Docker needs **nesting** and **keyctl** under Options → Features of the container. Restart it after changing them. A virtual machine is safer and needs neither.

## Trust the certificate

Planee creates its own certificate authority, because public ones do not serve offline servers. Copy `/opt/planee/planee-root-ca.crt` to each device over a channel you trust, and install it once. It is valid for about ten years. Until then, browsers show a warning.

Signed-in people can also download it in **Help → Invitations, account, and settings → Trust the Planee certificate**, which has these commands for Windows and Linux. Tell them the correct SHA-256 value in person or by phone, so they can check the download:

```sh
sha256sum /opt/planee/planee-root-ca.crt
```

- **Windows:** open the file and install it for the local machine in **Trusted Root Certification Authorities**. Or, in PowerShell as administrator, run `Import-Certificate -FilePath planee-root-ca.crt -CertStoreLocation Cert:\LocalMachine\Root`. The Planee agent adapter uses this store.
- **macOS:** add it to the System keychain and set it to **Always Trust**.
- **Ubuntu or Debian:** copy it to `/usr/local/share/ca-certificates/` and run `sudo update-ca-certificates`. The Planee agent adapter uses this store.
- **Arch or Manjaro:** copy it to `/etc/ca-certificates/trust-source/anchors/` and run `sudo update-ca-trust`.
- **Fedora or RHEL:** copy it to `/etc/pki/ca-trust/source/anchors/` and run `sudo update-ca-trust`.
- **Android:** in Settings, search for **CA certificate** and install it.
- **iPhone or iPad:** install the profile, then enable it in **Settings → General → About → Certificate Trust Settings**.
- **Firefox:** if it still warns, import the file in **Settings → Certificates → Authorities**.

Site certificates last hours and renew automatically, so the clocks on the server and devices must be correct.

## Update

Change the app, run `make bundle`, copy and extract the new bundle, then run this inside it:

```sh
sudo ./planee.sh deploy
```

Planee is unavailable while the script saves a backup, updates the database and starts the new version. Settings, data and the certificate authority are kept. If a step fails, the script restores the previous version and data. If the server loses power, run the same command again.

## Use a domain name behind a company proxy

A proxy such as nginx can give Planee a public name and certificate, for example `https://planee.example.com`. Company sign-in needs this.

1. In the company DNS, point the name at the proxy.
2. In Planee, open the account menu as a Platform Admin and select **System settings**. Enter `https://planee.example.com` as the **Public address** and the proxy's address, such as `192.0.2.43`, under **Proxy in front of Planee**. Without the second, all visitors share one sign-in limit.
3. Copy `/opt/planee/planee-root-ca.crt` to the proxy. It lets the proxy check that it reaches the real Planee server.
4. Add the site to the proxy. In nginx, `192.0.2.10` is the Planee server:

```nginx
# These two go beside the server blocks. A sign-in address holds a one-time code, so it stays out of the log.
map $http_upgrade $planee_connection { default upgrade; '' ''; }
map $uri $planee_log { /auth/callback 0; default 1; }

server {
    listen 80;
    server_name planee.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    server_name planee.example.com;
    ssl_certificate     /etc/letsencrypt/live/planee.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/planee.example.com/privkey.pem;
    access_log /var/log/nginx/planee.access.log combined if=$planee_log;

    location / {
        proxy_pass https://192.0.2.10;
        proxy_ssl_server_name on;
        proxy_ssl_name planee.example.com;
        proxy_ssl_verify on;
        proxy_ssl_trusted_certificate /etc/nginx/planee-root-ca.crt;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $planee_connection;
        # Live updates and chat are long-lived and must not wait in a buffer.
        proxy_buffering off;
        proxy_read_timeout 1h;
    }
}
```

Check the new address with the link that System settings shows after saving. The installation address keeps working beside it, so earlier links and coding agents need no change. People sign in once at the new address, and devices that use it do not need the Planee certificate.

## Company sign-in

Planee can use any OpenID Connect provider that supports PKCE and back-channel logout, and sends a session ID (`sid`). Register Planee there as a confidential service with `client_secret_basic`:

| Setting | Value |
| --- | --- |
| Base URL | `https://planee.example.com` |
| Redirect address | `https://planee.example.com/auth/callback` |
| Address after sign-out | `https://planee.example.com/` |
| Back-channel logout | `https://planee.example.com/auth/backchannel-logout` |
| Roles | One, such as `user`. Give it to everyone who may use Planee. |

Then open **System settings** in Planee, select **Allow sign-in with a company account**, and enter the address of the provider, the client ID and the client secret. Planee checks them before it saves. If the check fails, `sudo planee logs api` shows the reason. The Planee server has to reach the provider, and the provider has to reach Planee. Both clocks must be correct.

- **New people** get a Planee account on their first sign-in, without a workspace. They need an email address in the provider. Invite them to a workspace, or let them create one.
- **Existing accounts** are never matched by email alone. The person signs in with their password once, or selects **Connect company account** in Settings.
- **Roles** in Planee, including Platform Admin, are managed in Planee.
- **Passwords** keep working, also while the provider is down. Someone who loses access in the provider is signed out, but can still use a Planee password if they have one. Suspend them in **User management** too.
- **People without a password** cannot request a reset email. A Platform Admin can send them a reset link in **User management**.

## Everyday commands

```sh
sudo planee status
sudo planee logs
sudo planee backup
sudo planee rollback
sudo planee admin password-reset --email person@example.com
sudo planee admin platform-admin grant --email me@example.com
sudo planee admin settings reset
```

- **Backups** are in `/opt/planee/backups`. The five newest are kept. Copy them to another machine: they are on the same disk as the data, and they contain passwords, the key for saved secrets and the certificate authority's private key.
- **Attachments** are part of the database, so every backup contains them. With five backups on the same disk, plan for about six times their total size.
- **System settings:** if a wrong public address or company sign-in keeps people out, open Planee at its installation address and sign in with a password. `settings reset` removes the public address and the proxies and turns company sign-in off. The company sign-in details are kept.
- **Rollback** returns to the version and data from before the last update. It saves the current data first.
- **Users:** Platform Admins can invite people to an existing or new workspace, suspend and sign out people, and reset passwords, in **User management** in the account menu.
- **Deleting a workspace:** its Owner or a Platform Admin can delete it with everything in it, in **Workspace settings**. Only a database backup can bring it back.
- **Password resets:** Platform Admin accounts need the command above. Without a mail server, send the printed link to the account's owner. It works once, for 30 minutes.
- **Email:** to use a mail server later, set the SMTP values in `/opt/planee/.env` and run `sudo planee deploy`.
- **New address:** run `sudo planee deploy NEW_ADDRESS`. Devices keep trusting the server, but links that were already sent stop working.

## Move to another server

Deploy the bundle of the same version there, copy the backup directory over, and run `sudo planee rollback /path/to/backup`.
