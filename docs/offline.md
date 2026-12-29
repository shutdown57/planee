# Run Planee offline on an IPv4 address

One bundle installs Planee and updates it. The server needs Ubuntu 24.04 on 64-bit Intel or AMD, and no internet access. On another system, install Docker with the Compose plugin first.

## Build the bundle

On your development machine, with Docker and internet access:

```sh
make bundle
```

This creates `dist/planee-VERSION.tar` and `dist/planee-VERSION.tar.sha256`. The bundle contains no passwords. It is built from your working tree, and its version ends in `-dirty` when you have uncommitted changes. Copy both files to the server with `scp` or a USB drive.

## Install

On the server, use the address people will open:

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

## Everyday commands

```sh
sudo planee status
sudo planee logs
sudo planee backup
sudo planee rollback
sudo planee admin password-reset --email person@example.com
sudo planee admin platform-admin grant --email me@example.com
```

- **Backups** are in `/opt/planee/backups`. The five newest are kept. Copy them to another machine: they are on the same disk as the data, and they contain passwords and the certificate authority's private key.
- **Rollback** returns to the version and data from before the last update. It saves the current data first.
- **Users:** Platform Admins can invite people to an existing or new workspace, suspend and sign out people, and reset passwords, in **User management** in the account menu.
- **Deleting a workspace:** its Owner or a Platform Admin can delete it with everything in it, in **Workspace settings**. Only a database backup can bring it back.
- **Password resets:** Platform Admin accounts need the command above. Without a mail server, send the printed link to the account's owner. It works once, for 30 minutes.
- **Email:** to use a mail server later, set the SMTP values in `/opt/planee/.env` and run `sudo planee deploy`.
- **New address:** run `sudo planee deploy NEW_ADDRESS`. Devices keep trusting the server, but links that were already sent stop working.

## Move to another server

Deploy the bundle of the same version there, copy the backup directory over, and run `sudo planee rollback /path/to/backup`.
