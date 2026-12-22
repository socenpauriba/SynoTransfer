# Personal DSM accounts

[Català](dsm-directory.md)

By default, only accounts in `team` can sign in. The optional local directory lets people with a local DSM account and File Station access sign in with their exact NAS username and password. SynoTransfer still requires its own second factor. Folder permissions and the service account’s access limits still apply.

## Who can sign in

- The exporter excludes system and package accounts, the built-in guest, DSM administrators, the configured service account and `team` entries marked `disabled`. It does not import domain or LDAP accounts.
- A manually created service account can look like a person. Add its name to `excludeUsers` or its group to `excludeGroups`. Do this whenever you create a new service account. Exclusion matching ignores case.
- Only a `team` member with `admin` can administer SynoTransfer. Entries in `team` keep their `publish` flag and any explicit email address. A blank address falls back to the DSM address. People without a valid address can sign in but cannot receive email notifications.
- Other accounts can send and request files. By default, they can also share originals they can read in the enabled folders. To restrict sharing originals to specific groups, set `"publishGroups": ["editors"]` inside `directory`. This list does not restrict dashboard sign-in.

The count represents accounts eligible to attempt sign-in. File Station checks access at login. The web container never needs the NAS administrator’s credentials.

Once a new account has synced, open **Administration → Team** and issue a setup code for its first authenticator. The code expires after 24 hours. Issuing another code invalidates the previous one. People who already have a second factor can continue signing in as usual.

## Docker Compose on the NAS

Use a version with `check-directory` and migration 008. Keep a private backup of your current configuration. Copy `private/app/config.local.json` to `private/app/directory-preview.json`, retaining the application owner and mode `0600`.

Add the following `directory` property inside `nas` and replace the example names. Keep at least one SynoTransfer administrator in `team` who is a regular DSM user.

```json
{
  "directory": {
    "file": "/run/synotransfer/dsm-users.json",
    "excludeUsers": ["backup-service"],
    "excludeGroups": ["automation"]
  }
}
```

Run `scripts/dsm_directory.py` on the host with permission to query local accounts. Review the script and protect it and its parent directory against unauthorized changes. Use a fixed local copy. Keep `private/app` private (`0700`) and mount it read-only in the app container.

1. From the Compose directory on the NAS, run these checks in order. The first command only reports counts. The second writes a private file with names, UIDs, email addresses and groups for eligible accounts. The last simulates the import in a transaction and rolls it back. Stop if there are conflicts or the administrator count differs from what you expect.

```sh
python3 -I -B scripts/dsm_directory.py private/app/directory-preview.json --check
python3 -I -B scripts/dsm_directory.py private/app/directory-preview.json
scripts/compose exec -T -e ST_CONFIG=/run/synotransfer/directory-preview.json app /synotransfer check-directory
```

2. Schedule a refresh every 15 minutes on the NAS. In DSM Task Scheduler, use absolute paths and the final `config.local.json`. The exporter replaces the snapshot atomically and preserves the previous copy when a query fails.

```sh
python3 -I -B scripts/dsm_directory.py private/app/config.local.json
```

3. Once transfers have finished, replace `config.local.json` with the verified preview and restart only `app`. Check sign-in with a regular account. Go to **Administration → Storage → Team access** to check the count and the last sync time.

## Revocation and recovery

SynoTransfer loads the snapshot at startup and checks it every minute. When an account disappears, SynoTransfer ends its sessions and stops serving its links. For urgent revocation, invalidate sessions in DSM and refresh the snapshot immediately. A different UID under the same name or a different name under the same UID blocks the account. Avoid reusing both a former member’s name and UID. Review their links and second factor before any reassignment.

A missing, invalid or more than 45-minute-old snapshot blocks dashboard access and links for affected accounts, including those in `team`. Data retention still follows each link’s policy. Check the task and refresh the snapshot. Some users may need to sign in again to restore File Station access.

To return to manual access, stop the export, remove only `nas.directory` and restart `app` when idle. Only enabled `team` accounts will be able to sign in. Remove the private snapshot when you no longer need it.

The exporter reads names and IDs from the [local system account list](https://docs.python.org/3/library/pwd.html#pwd.getpwall) and checks each against `synouser --get`. See [Synology’s reserved DSM identifiers](https://kb.synology.com/en-us/DSM/tutorial/UID_GID_reserved_by_Synology). Account details may be formatted differently across DSM releases. Repeat the checks after upgrading DSM.
