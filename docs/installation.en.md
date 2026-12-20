# Install SynoTransfer with Docker Compose

[Guia en català](installation.md)

Use a Linux host with Docker Compose v2, Python 3.10 or later and access to Synology File Station over HTTPS. Compose runs PostgreSQL and the application on the same host. Start with a dedicated test folder.

## Accounts and storage

- Give each team member a personal Synology account with File Station access. Grant read access for sharing and permission to create files and subfolders for requests.
- Create a separate service account with read and write access only to the folders you want to enable. SynoTransfer reads files back to verify delivery. Keep this account out of `team`.
- Choose one team member as the SynoTransfer administrator by setting `admin` to `true`. Use non-administrator NAS accounts for everyone. The connector rejects accounts that File Station identifies as DSM administrators.

Check inherited permissions. Use File Station paths such as `/Studio/Inbox` in `nas.roots`. The NAS certificate must be valid for `nas.host`. SynoTransfer connects to the private address `nas.ip` and checks the certificate against that hostname.

The default staging area holds 10 GiB and reserves another 2 GiB of free space. Adjust `capacity` and `minFree` in bytes. Use a protected volume because staged files are stored in plaintext. A request needs space for each individual file. A temporary send needs space for the entire batch.

## Prepare the installation

Choose separate HTTPS hostnames for your private dashboard and public links. From the repository root, copy the [example profile](../deploy/installation.example.json).

```sh
cp deploy/installation.example.json installation.json
```

Edit `installation.json`. Set both URLs, the NAS hostname, IP, HTTPS port, service account, allowed folders, inbox and team. Keep the internal listening addresses and secret file paths. Leave `sourceURL` empty to serve the corresponding source from the image. If you override it, provide the exact source for the installed version, including any modifications.

```sh
python3 -B scripts/configure.py --check installation.json
python3 -B scripts/configure.py installation.json
scripts/compose config --quiet
```

The setup script prompts for credentials locally. Store a separate protected backup of `private/`, especially the master key. The app uses your UID and GID, or `10001:10001` when configured as root. The database creates a restricted role on first start.

## Start the services

```sh
scripts/compose build app
scripts/compose up -d db
scripts/compose run --rm app validate-config
scripts/compose run --rm app check
scripts/compose up -d app
scripts/compose ps
```

The `check` command verifies access to the configured inbox. Keep the database, DSM and File Station private.

## HTTPS and first sign-in

Follow the [reverse proxy example](../deploy/nginx.example.conf). Route the dashboard to `127.0.0.1:8480` and public links to `127.0.0.1:8481`. Restrict the dashboard to your LAN or VPN. Preserve `Host` and `Origin` and support `HEAD`, `PATCH`, range requests and 4 MiB chunks. Exclude link paths, cookies and request bodies from logs. Only set `trustedProxies` to addresses of proxies that overwrite `X-Real-IP`.

Before sending a link, check `/healthz` on both hosts. Confirm that `/api/admin` on the public host returns 404 and `/api/me` on the dashboard returns 401 when signed out. Check `/source` and `/license`. Sign in with your personal account and enroll a second factor. Test a request with a small file and check the receipt against the saved file.

## Email

The test inbox captures messages locally. HTTPS installations need a working provider for email invitations and access codes. Configure an authorized sender in `mail.from`. For SMTP, set the host, port and `tls` or `starttls`. For Amazon SES, set the region and provide credentials for [SES v2 SendEmail](https://docs.aws.amazon.com/ses/latest/APIReference-V2/API_SendEmail.html) during setup. In the admin dashboard, send a test to an authorized mailbox and verify delivery before enabling the provider.
