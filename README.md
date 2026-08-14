<div align="center">

# MawtEmail

**Self-hosted mail server: SMTP + IMAP + POP3 + modern webmail, in a single Go binary.**

<p>
  <a href="https://github.com/mawt-dev/MawtEmail/releases"><img src="https://img.shields.io/github/v/release/mawt-dev/MawtEmail?style=for-the-badge" alt="Latest release" /></a>
  <a href="https://github.com/mawt-dev/MawtEmail/releases"><img src="https://img.shields.io/github/downloads/mawt-dev/MawtEmail/total?style=for-the-badge" alt="Downloads" /></a>
  <a href="https://github.com/mawt-dev/MawtEmail/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/mawt-dev/MawtEmail/ci.yml?style=for-the-badge" alt="CI" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-blue?style=for-the-badge" alt="License" /></a>
</p>

<p>
  <a href="https://mawt.cc"><strong>Website</strong></a>
  ·
  <a href="https://mail.mawt.cc"><strong>Webmail</strong></a>
  ·
  <a href="README.zh-CN.md">简体中文</a>
</p>

</div>

## What is MawtEmail?

MawtEmail is a complete mail system you host on your own server. It talks SMTP to the internet, stores mail on disk, and gives your users a webmail client and a REST API. No mail relay needed, no per-user license — set your MX record and it starts receiving mail.

<table>
  <tr>
    <td width="50%">
      <h3>Full protocol stack</h3>
      <p>Receives mail on port 25 (MX), accepts submissions on 587 (STARTTLS) and 465 (implicit TLS), and serves IMAP4rev1 on 993 for Outlook, Thunderbird and Foxmail. POP3 included.</p>
    </td>
    <td width="50%">
      <h3>Webmail built in</h3>
      <p>A React webmail client ships inside the binary: login, inbox, reading, compose, search, calendar, contacts and cloud files. No separate frontend to deploy.</p>
    </td>
  </tr>
  <tr>
    <td>
      <h3>Deliverability done right</h3>
      <p>Outbound DKIM signing, inbound SPF/DKIM verification, DMARC policy handling, greylisting, DNSBL and optional ClamAV scanning. Works with Let's Encrypt or self-signed certificates.</p>
    </td>
    <td>
      <h3>Single binary, two containers</h3>
      <p>The server is one Go binary with the web frontends embedded. Deployment is one <code>docker compose up</code> (app + PostgreSQL), or a one-click install from the 1Panel app store.</p>
    </td>
  </tr>
</table>

## Features

- **SMTP server** — inbound MX on 25; submission on 587 (STARTTLS) and 465 (implicit TLS); STARTTLS per RFC 3207
- **IMAP / POP3** — IMAP4rev1 with UIDPLUS / MOVE / IDLE and folder management on 993; POP3 with STLS
- **Webmail** — three-pane client in React 19 + Tailwind CSS 4: conversation view, reply / forward, batch operations, .eml export, scheduled sending and recall
- **Admin console** — separate control panel (domain / users / aliases / mail groups / outbox queue / DMARC reports) served from the same binary on its own port
- **Security** — DKIM (RFC 6376), SPF (RFC 7208), DMARC, TOTP 2FA, argon2id password hashing, login audit and device management
- **Antispam & antivirus** — greylisting, DNSBL, spam folder, optional ClamAV scanning
- **Storage** — Maildir files + PostgreSQL metadata, async outbox queue with retry
- **Operations** — Prometheus `/metrics`, one-command backup, health endpoint, non-root Docker image

## Quick start

### Docker Compose (any Linux server)

```bash
git clone https://github.com/mawt-dev/MawtEmail.git
cd MawtEmail
cp .env.example .env
# edit .env: POSTGRES_PASSWORD and MAWT_JWT_SECRET
docker compose up -d --build
```

On first start the server creates the admin account `admin@<your-domain>` and prints a generated password to the container log:

```bash
docker compose logs mawtemail | grep 默认管理员
```

Then point your DNS at the server (MX / SPF / DKIM / DMARC records) and open `http://<server>:52100`. The complete walkthrough — ports, DNS, keys, reverse proxy, 1Panel — is in [deploy/README.md](deploy/README.md).

### 1Panel app store (one click)

`deploy/1panel/` is a ready-made 1Panel app package: upload it to `/opt/1panel/resource/apps/local`, hit "Update app list" in the app store, and install with the domain / hostname / public URL you want. The init script generates the DKIM key and prints the DNS record for you. See [deploy/1panel/README.md](deploy/1panel/README.md).

### From source (development)

Requires Go 1.26+, Node 22+, PostgreSQL 16.

```bash
createdb mawtemail
cp config.example.yaml config.yaml   # set database.dsn and auth.jwt_secret
go run ./cmd/mawtemail -config config.yaml   # runs migrations automatically, serves :52100

cd web && npm install && npm run dev         # frontend dev server, proxies /api to :52100
```

Create the first domain and user:

```bash
go run ./cmd/mawtctl -config config.yaml domain-add --name example.com --primary
go run ./cmd/mawtctl -config config.yaml user-add --domain example.com --local alice --password 'strong-password' --admin
```

## Desktop & mobile clients

- **Webmail** — bundled with the server, works on any browser. The public instance runs at <https://mail.mawt.cc>.
- **Windows package** — `MawtEmail-windows-amd64.zip` (server binary + mawtctl + sample config) in [Releases](https://github.com/mawt-dev/MawtEmail/releases).
- **Android package** — `MawtEmail-android.apk` (webmail wrapped as a native app) in [Releases](https://github.com/mawt-dev/MawtEmail/releases).

## Database schema

Schema is versioned as numbered SQL migrations in [`migrations/`](migrations/) and applied automatically at startup. [`db/schema.sql`](db/schema.sql) is a merged snapshot of all migrations, regenerated with:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\export-db.ps1
```

## REST API

| Method | Path | Description |
| --- | --- | --- |
| POST | `/api/v1/auth/login` | Login, returns JWT |
| POST | `/api/v1/auth/refresh` | Refresh token |
| GET | `/api/v1/me` | Current user |
| GET | `/api/v1/mailboxes` | Folder list |
| GET | `/api/v1/mails` | Mail list (paging, folder filter, threads) |
| GET | `/api/v1/mails/{id}` | Mail detail (body / attachments) |
| GET | `/api/v1/mails/{id}/raw` | Download original .eml |
| PATCH / DELETE | `/api/v1/mails/{id}` | Flag / move / delete |
| POST | `/api/v1/mails/batch` | Batch delete / move / flag |
| GET | `/api/v1/search` | Full-text search |
| POST | `/api/v1/send` | Send (reply / forward / scheduled) |
| GET | `/api/v1/outbox` | Outbox queue (scheduled / recall) |
| GET/POST/PUT/DELETE | `/api/v1/contacts` | Contacts |
| GET/POST/PUT/DELETE | `/api/v1/calendar/events` | Calendar events |

All endpoints except login / refresh / reset require `Authorization: Bearer <token>`.

## Tech stack

| Layer | Technology |
| --- | --- |
| Backend | Go 1.26 (self-contained SMTP / IMAP / POP3 / JWT, no framework) |
| Frontend | React 19 + TypeScript + Vite 6 + Tailwind CSS 4 |
| Database | PostgreSQL 16 (pgx v5, SQL migrations) |
| Storage | Maildir |
| Deployment | Multi-stage Docker image + Docker Compose + 1Panel app package |

## Project structure

```
cmd/mawtemail       Server entry (HTTP + SMTP + delivery queue)
cmd/mawtctl         Admin CLI (domains / users / keys / backup)
internal/api        REST API + JWT auth
internal/smtp       SMTP server (STARTTLS / SMTPS / AUTH / inbound)
internal/imap       IMAP4rev1 server
internal/pop3       POP3 server
internal/dkim       DKIM signing & verification
internal/queue      Outbox delivery queue
internal/storage    Maildir storage
internal/store      PostgreSQL access
web/                Webmail client (React)
admin/              Admin console (React)
migrations/         Numbered SQL migrations (auto-applied)
db/                 Merged schema snapshot (generated)
deploy/             Production deployment guide + 1Panel app package
```

## FAQ

<details>
<summary><strong>Can I send mail to Gmail / Outlook with this?</strong></summary>

Yes, provided your server is reachable and properly configured: open port 25 in and out (most cloud providers block outbound 25 by default — request an unblock), set MX / SPF / DKIM / DMARC records, and ideally a PTR record for your mail hostname. The guide in [deploy/README.md](deploy/README.md) covers all of it.
</details>

<details>
<summary><strong>Do I need a mail relay service?</strong></summary>

No. MawtEmail delivers directly to recipient MX servers. A relay is only useful if your provider refuses to unblock port 25.
</details>

<details>
<summary><strong>Where are mails stored?</strong></summary>

Message files in Maildir format under the `maildata` volume; envelopes, flags and indexes in PostgreSQL. No mail content goes into the database.
</details>

<details>
<summary><strong>How do I back up?</strong></summary>

`mawtctl backup` dumps the database and copies the mail store. In Docker: `docker compose exec mawtemail mawtctl backup`. Also back up the `keys/` directory (DKIM private key, TLS certificates).
</details>

<details>
<summary><strong>Is registration open by default?</strong></summary>

No. Self-registration is off; the admin creates users with `mawtctl user-add`. It can be enabled in the admin console (registration settings) with trusted-email verification, review, and domain whitelist options.
</details>

<details>
<summary><strong>How do I report a bug or request a feature?</strong></summary>

Open an issue on <a href="https://github.com/mawt-dev/MawtEmail/issues">GitHub Issues</a>.
</details>

## Star history

<a href="https://www.star-history.com/#mawt-dev/MawtEmail&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=mawt-dev/MawtEmail&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=mawt-dev/MawtEmail&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=mawt-dev/MawtEmail&type=Date" />
  </picture>
</a>

## License

[Apache License 2.0](LICENSE)

© 2026 MawtEmail Contributors
