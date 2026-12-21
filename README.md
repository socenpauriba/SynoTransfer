[![SynoTransfer. Send and request files with your Synology NAS.](docs/cover-en.png)](docs/installation.en.md)

<p align="center">
  <a href="https://github.com/socenpauriba/SynoTransfer/stargazers"><img alt="Stars on GitHub" src="https://img.shields.io/github/stars/socenpauriba/SynoTransfer?style=for-the-badge&amp;label=Stars&amp;labelColor=0c4036&amp;color=a5d595"></a>
  <a href="https://github.com/socenpauriba/SynoTransfer/forks"><img alt="Forks on GitHub" src="https://img.shields.io/github/forks/socenpauriba/SynoTransfer?style=for-the-badge&amp;label=Forks&amp;labelColor=0c4036&amp;color=a4f3d5"></a>
  <a href="https://github.com/socenpauriba/SynoTransfer/graphs/contributors"><img alt="Contributors on GitHub" src="https://img.shields.io/github/contributors/socenpauriba/SynoTransfer?style=for-the-badge&amp;label=Contributors&amp;labelColor=0c4036&amp;color=ffb26f"></a>
  <a href="README.ca.md"><img alt="Llegeix en català" src="docs/catala.svg"></a>
</p>

**SynoTransfer** is a self-hosted file transfer service for Synology NAS. Send a client a download link or ask them to upload files straight to a project folder. Recipients use their browser and never need a DSM account.

| What you want to do | How it works |
|---|---|
| Send files from your computer | Upload a batch and share it once every file has been verified. Copies are retained until the link expires or you revoke it. |
| Request files | Choose the inbox or a folder where both you and the service account can write. Each file gets its own receipt after SynoTransfer reads it back from the NAS and verifies its SHA-256 checksum. Senders can retry just the files that failed. |
| Share files already on the NAS | Link to the originals. Publish changes automatically or approve them first. New files are included by default, with a separate setting for each link. |

Your team signs in with individual Synology accounts and a second factor. An administrator sets access rules, link limits and default branding. Team members can change the design and message for each transfer or request. List individual accounts in `team` or [sync personal accounts, groups and email addresses from DSM](docs/dsm-directory.en.md).

Administrators can allow links with no expiry independently for each link type. Owners can [change the expiry](docs/installation.en.md#link-expiry) of an active link without changing its URL.

The dashboard, public pages and email templates are available in English and Catalan. Choose SMTP or Amazon SES to send mail. The default test inbox keeps messages local.

## Install SynoTransfer

Follow the **[Docker Compose installation guide](docs/installation.en.md)** to set up File Station, PostgreSQL and HTTPS. By default, one domain serves the dashboard at `/` and recipients open links under `/l/…`. To keep the dashboard on a private network or VPN, set `panelURL` to a second hostname.

The [Docker image](https://github.com/socenpauriba/SynoTransfer/pkgs/container/synotransfer) runs on Linux amd64 and arm64. You can [follow tested builds of `main`](docs/installation.en.md#install-the-published-image) or download a [numbered release](https://github.com/socenpauriba/SynoTransfer/releases).

Version `0.1.0-beta.1` is a beta. Tests with a physical NAS cover concurrent uploads, reads after dashboard sign-out and partial downloads. Large batches of several hundred gigabytes, deployment on the target NAS and live mail delivery still need testing.

## Build and test

You need Go 1.26.12 or later and Python 3.10 or later. The server uses PostgreSQL.

```sh
make all
bin/synotransfer version
make test
```

`make all` builds the server and the source archive served at `/source`. Run `make dist` to package the binary, source and license notices for Linux (amd64 and arm64) and macOS (Apple Silicon).

## Documentation and contributions

The detailed guides below are in Catalan.

- [Using the beta, permissions and limits](docs/beta.md)
- [Operations, troubleshooting and recovery](docs/operations.md)
- [Local tests and NAS measurements](docs/testing.md)
- [Contributing code or a translation](CONTRIBUTING.md)
- [Reporting a security issue privately](SECURITY.md)
- [Original technical assessment](docs/initial-overview.md)

To add a language, copy [locales/en](locales/en) into a new language directory. Translate the values, preserve the placeholders and add the new files to the [source manifest](.dockerignore). Run `make all` and `go test -run TestCatalogs .` before opening a pull request.

## License

SynoTransfer is an independent project licensed under the [GNU AGPLv3](LICENSE) (`AGPL-3.0-only`). It is unaffiliated with Synology. The source archive includes [third-party notices](licenses/README.md).
