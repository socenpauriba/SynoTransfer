# Install SynoTransfer with Docker Compose

[Guia en català](installation.md)

Use a Linux host with Docker Compose v2, Python 3.10 or later and access to Synology File Station over HTTPS. Compose runs PostgreSQL and the application on the same host. Start with a dedicated test folder.

## Accounts and storage

- Give each team member a personal Synology account with File Station access. Grant read access for sharing and permission to create files and subfolders for requests.
- Give the service account read access to discover originals. For upload destinations, it also needs to create folders and write files. SynoTransfer reads files back to verify delivery. Keep this account out of `team`.
- Choose one team member as the SynoTransfer administrator by setting `admin` to `true`. Use non-administrator NAS accounts for everyone. The connector rejects accounts that File Station identifies as DSM administrators.

By default, only exact DSM usernames listed in `team` can sign in. On the NAS you can also [sync local DSM accounts, groups and email addresses](dsm-directory.en.md). File Station checks credentials and folder permissions in both modes.

Set `email` for notifications and `publish` for sharing originals. Application roles grant no additional NAS permissions. After changing `private/app/config.local.json`, restart only the `app` service once transfers have finished.

Check inherited permissions. Use File Station paths such as `/Studio/Inbox` in `nas.roots`. The NAS certificate must be valid for `nas.host`. SynoTransfer connects to the private address `nas.ip` and checks the certificate against that hostname.

### Shared inbox and additional destinations

By default, the team member and the service account both need write access to the destination. The installation profile supports two optional settings under `nas`.

- Set `"sharedInbox": true` to let team members who can read `nas.inbox` request files there. The service account saves each batch in a new folder. The exception only applies while that exact path is the default inbox. All other destinations, including subfolders, still require write access for both accounts.
- Set `"discoverShares": true` to control discovery for upload destinations and originals separately under **Administration → Storage**. Both the member and the service account need write access to use a new destination.

Everyone with read access to a shared inbox can see other people's deliveries. Keep temporary and pending files in private folders outside the inbox. Test access with a regular account before making the service available.

The default staging area holds 10 GiB and reserves another 2 GiB of free space. Adjust `capacity` and `minFree` in bytes. Use a protected volume because staged files are stored in plaintext. A request needs space for each individual file. A temporary send needs space for the entire batch.

### Sharing originals from new folders

Discovery for originals is off by default, even if you already discover upload destinations. If `nas.discoverShares` is already `true`, these steps require no container restart.

1. In DSM, give the service account and the people sharing originals read access to the new folder. Each person also needs permission to publish in SynoTransfer.
2. Under **Administration → Storage → Shared folder discovery**, enable sharing originals and save the changes. You can exclude paths such as `/Projects/Private`, one per line. Each exclusion also covers subfolders.
3. Reopen the folder picker in **Share originals**. SynoTransfer checks File Station when the picker opens. For subsequent folders, grant the permissions in DSM and reopen the picker.

Both discovery options skip `home`, `homes`, `docker` and any share with a path already listed in `nas.roots`. For example, configuring `/Studio/Inbox` keeps the rest of `/Studio` out of discovery. Fixed paths retain their existing rules. Source exclusions do not affect upload destinations.

SynoTransfer reads originals through the member’s account. If either account loses access to a discovered path, existing links stop serving the affected content. Disabling discovery also blocks access to those paths. To withdraw a link permanently, revoke it.

## Link expiry

Under **Administration → Policies**, allow links with no expiry separately for sends, requests and shares. Only requests allow this on a fresh install. A new link starts with the usual number of days. Select **No expiry** when creating it or change the expiry on an active link. A new duration starts on the day of the change. The URL, protection and usage counters stay the same. Disabling the option leaves published links unchanged. Expired and revoked links cannot be reopened.

Undated sends keep their copies until revoked or given an expiry that passes. For active requests and shares with no expiry, SynoTransfer checks the encrypted File Station session once per minute. Beyond `grantHours` only these links can use that session. Each operation still checks the current NAS permissions. The dashboard session does not get extended.

If DSM ends the session, sign back in with two factors. An undated request automatically retries a pending file only if the missing session was the sole reason and no write was attempted. Uncertain writes still require review. Disconnecting the NAS also stops access for links with no expiry.

## Private deliveries

Enable notifications in your account and on a request to receive a single summary when every file in a submission has a result. The email links to the batch in the dashboard. Only the signed-in request owner can use that page to download individual saved files or a ZIP of the verified files. Administrative alerts and receipts to verified senders are separate.

Closing the public request stops incoming uploads. Existing deliveries remain available to their owner while the destination is enabled and their personal NAS account can read the original files. SynoTransfer checks each block against the verified upload before sending it. Deliveries from older versions require an extra read of the original to verify its digest.

## Prepare the installation

Choose one HTTPS hostname. By default the sign-in page is reachable wherever the links are reachable. To put the dashboard on a LAN or VPN, add a second hostname using `"panelURL": "https://team.example.org"`. Existing installations with two hostnames keep their routes. Copy the [example profile](../deploy/installation.example.json) from the repository root.

```sh
cp deploy/installation.example.json installation.json
```

Edit `installation.json`. Set `publicURL` (for example `https://send.example.org`, without a trailing slash), the NAS hostname, IP, HTTPS port, service account, allowed folders, inbox and team. Keep the internal listening addresses and secret file paths. Leave `sourceURL` empty to serve the corresponding source from the image. If you override it, provide the exact source for the installed version, including any modifications.

```sh
python3 -B scripts/configure.py --check installation.json
python3 -B scripts/configure.py installation.json
scripts/compose config --quiet
```

The setup script prompts for credentials locally. Store a separate protected backup of `private/`, especially the master key. The app uses your UID and GID, or `10001:10001` when configured as root. The database creates a restricted role on first start.

## Install the published image

The [public image](https://github.com/socenpauriba/SynoTransfer/pkgs/container/synotransfer) supports Linux amd64 and arm64. To follow the latest tested build of `main`, start a fresh installation with these commands.

```sh
python3 -B scripts/update.py --install
scripts/compose ps
scripts/compose run --rm app check
```

Keep using `scripts/compose` so that Compose reads the selected image from `private/image.ref`. Run `python3 -B scripts/update.py --check` to pull the current build without restarting. The NAS needs outbound access to GitHub Container Registry. No GitHub credentials are required.

To enable automatic updates, create a user-defined script in [DSM Task Scheduler](https://kb.synology.com/en-af/DSM/help/DSM/AdminCenter/system_taskscheduler?version=7). Use an account authorized to run Docker and access this private installation. Restrict write access to the project directory to trusted administrators. Adjust the path, run it once and check the result before scheduling it every 15 minutes.

```sh
set -eu
export PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
cd /volume1/docker/synotransfer
exec python3 -B scripts/update.py
```

The updater skips stopped or busy applications. It validates the profile and replaces only the app during a brief interruption. It checks container health before recording the new version. If startup fails with the same database schema, it tries to restore the prior image. A failed build stays blocked until a different image arrives or you run `python3 -B scripts/update.py --retry`.

Before a schema change, the updater stops the app and verifies a database and staging backup under `backups/`. Allow space and time for a complete copy. Keep separate backups of your keys and NAS files. If a migration may have run and startup fails, disable the task, restrict public access and inspect `private/update.pending` before recovery. Never run old code against a newer database. The [recovery guide](operations.md) and [updater reference](updates.md) are in Catalan.

This task leaves the host scripts, Compose file and PostgreSQL image unchanged. Review those files separately when upgrading the installation kit. Periodically review space used by backups and retained images.

## Build locally instead

For a separate installation managed from source, use these commands after creating the profile.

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

With one hostname, forward all paths on port 443 to `http://127.0.0.1:8480`. The dashboard opens at `/` and uses `/team/api/`. Recipient pages open under `/l/` and use `/api/`. Each session has its own cookie name and path. Both pages share a browser origin. The application only listens on the first port.

If you set `panelURL`, route that host to `127.0.0.1:8480` and `publicURL` to `127.0.0.1:8481`. Restrict the dashboard host to the intended network. Adapt the [reverse proxy example](../deploy/nginx.example.conf). Preserve `Host` and `Origin` and support `HEAD`, `PATCH`, range requests and 4 MiB chunks. Exclude link paths, cookies and request bodies from logs. Only set `trustedProxies` to addresses of proxies that overwrite `X-Real-IP`.

Check `/healthz` on each host. When signed out, expect 401 at `/team/api/me` on a single domain or `/api/me` on a separate dashboard host. In both modes `/api/admin` on the public host should return 404. Check `/source` and `/license`. Sign in with your personal account and enroll a second factor. Test a request with a small file and compare the receipt with the saved file.

## Email

The test inbox captures messages locally. HTTPS installations need a working provider for email invitations and access codes. Configure an authorized sender in `mail.from`. For SMTP, set the host, port and `tls` or `starttls`. For Amazon SES, set the region and provide credentials for [SES v2 SendEmail](https://docs.aws.amazon.com/ses/latest/APIReference-V2/API_SendEmail.html) during setup. In the admin dashboard, send a test to an authorized mailbox and verify delivery before enabling the provider.

## Malware detection

SynoTransfer can look up the SHA-256 fingerprint of each file on [VirusTotal](https://docs.virustotal.com/reference/file-info). It sends only the fingerprint. File contents, names and sender details stay on your server.

1. Create a VirusTotal account and copy the API key from your profile.
2. Save it on a single line in `private/app/virustotal.key`, with mode `600` and the same owner as the other keys.
3. Add this block at the top level of `private/app/config.local.json`. For a new installation, add it to `installation.json` and `configure.py` will ask for the key.

```json
"virusTotal": {"keyFile": "/run/synotransfer/virustotal.key"}
```

4. Restart the `app` service when no transfers are running. Test the connection under **Administration → Policies**.

Once the key is configured, incoming files are checked. Checks on files you upload to send have their own setting, which is off by default. Originals shared from the NAS are not checked.

| Result | Incoming files | Files to send |
|---|---|---|
| Any engine detects a threat | Held under pending deliveries. An administrator can open the report, then approve or discard the file. | Blocked. Create the transfer again without the file. |
| Unknown to VirusTotal | Delivered and marked as unknown. | Accepted and marked as unknown. |
| Lookup failed | Delivered and marked as not checked. | Accepted and marked as not checked. |

A fingerprint only identifies files that VirusTotal has already seen. An unknown file can contain malware, including a variant of a known sample. Keep antivirus software on the computers that open the files.

The [public key](https://docs.virustotal.com/reference/public-vs-premium-api) allows 4 lookups a minute and 500 a day. VirusTotal forbids its use in commercial products or services and in business workflows that do not contribute new files. SynoTransfer waits 16 seconds between lookups, so a batch of 100 files can take about 27 minutes. Files that would wait longer than two hours are delivered without a check. After two consecutive failures, lookups pause for ten minutes and deliveries continue.
