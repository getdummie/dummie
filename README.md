<p align="right">
  <a href="https://zerodha.tech"><img src="https://zerodha.tech/static/images/github-badge.svg" alt="Made at Zerodha Tech" /></a>
</p>

<p align="center">
  <img src="website/public/logo.svg" alt="dummie" width="80">
</p>

<h1 align="center">dummie</h1>

<p align="center">
  Your own computer in the cloud. Ready in seconds, sealed off from everything
  else, and yours for as long as you need it.<br>
  Self-hosted microVM sandboxes for untrusted and AI-generated code.
</p>

<p align="center">
  <a href="https://github.com/getdummie/dummie/releases/latest"><img src="https://img.shields.io/github/v/release/getdummie/dummie?style=flat-square" alt="Latest release"></a>
  <a href="https://hub.docker.com/r/codingcoffee/dummie-control"><img src="https://img.shields.io/docker/pulls/codingcoffee/dummie-control?style=flat-square" alt="Docker pulls"></a>
  <a href="control/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/getdummie/dummie?filename=control%2Fgo.mod&style=flat-square" alt="Go version"></a>
  <a href="https://chromewebstore.google.com/detail/dummie/hkjebhpmjaibejnecbbeocgndmheofil"><img src="https://img.shields.io/chrome-web-store/v/hkjebhpmjaibejnecbbeocgndmheofil?style=flat-square&label=chrome&color=48D597" alt="Chrome Web Store"></a>
  <a href="https://addons.mozilla.org/en-US/firefox/addon/dummie/"><img src="https://img.shields.io/amo/v/dummie?style=flat-square&label=firefox&color=48D597" alt="Firefox Add-ons"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/getdummie/dummie?style=flat-square" alt="License"></a>
  <a href="https://github.com/getdummie/dummie/commits/main"><img src="https://img.shields.io/github/last-commit/getdummie/dummie?style=flat-square" alt="Last commit"></a>
</p>

<p align="center">
  <a href="https://www.dummie.dev">Website</a> ·
  <a href="https://www.dummie.dev/architecture">Architecture</a> ·
  <a href="#features">Features</a> ·
  <a href="SELF_HOSTING.md">Self-hosting</a>
</p>

<img alt="hero" src="https://github.com/user-attachments/assets/90ea3e73-4f99-49e5-a19f-a5b35d6a41a3" />

---

## Why dummie

- **A VM, not a container.** Every machine gets its own kernel, filesystem and
  network stack behind a hardware boundary. Code you did not write has nothing
  to escape into.
- **Boots in seconds.** The guest kernel is built in-tree and stripped to what
  a short-lived machine needs, so cold boot is fast enough to sit in a request
  path.
- **Self-hostable end to end.** A control plane you run once, and as many KVM
  hosts as you want behind it. Open source, AGPL-3.0.

## Features

- **Default-deny egress.** A machine talks to nothing until you allow a domain
  and port. Every attempt is logged as allowed or blocked, with Suricata
  watching the traffic.
- **Destination groups.** Admin-managed sets of allowed destinations that VMs
  reference live, so one change reaches every machine using the group.
- **Keys never touch the VM.** Clone private GitHub or GitLab repos and call
  OpenAI or Anthropic from inside a machine. The host adds the credential on
  the way out.
- **LLM usage tracking.** Per-provider keys are stored encrypted, and token
  usage and cost are recorded per request.
- **Connections survive upgrades.** `dpipe` owns the connection, not `dproxy`,
  so shipping a new `dproxy` disconnects nobody.
- **SSH, web and desktop.** `ssh <vm>@your.domain`, a shareable link to what is
  running on the machine, and a full desktop in the browser over RDP.
- **Custom domains.** Point your own domain at a VM, with certificates issued
  over ACME.
- **FSx for OpenZFS disks.** Optionally keep VM disks on FSx, cloned from a
  golden snapshot per OS image, so compute and storage scale separately.
- **Edge routing.** Put an edge in front of several hosts sharing a domain. It
  routes http by Host, https by SNI and ssh by login name, holding no
  certificates.
- **Custom OS images and kernels.** Upload kernels, build OS images from OCI
  images, and pick them per VM.
- **Workspace layouts.** Arrange terminal, browser and chat panels on a grid,
  saved per VM.
- **Browser extension.** Chat with the agent on a VM from a side panel, with
  your open tabs as its context, and manage the VM's allowed destinations.

  <a href="https://chromewebstore.google.com/detail/dummie/hkjebhpmjaibejnecbbeocgndmheofil"><img src="https://developer.chrome.com/static/docs/webstore/branding/image/mPGKYBIR2uCP0ApchDXE.png" alt="Available in the Chrome Web Store" height="48"></a> <a href="https://addons.mozilla.org/en-US/firefox/addon/dummie/"><img src="https://blog.mozilla.org/addons/files/2020/04/get-the-addon-fx-apr-2020.svg" alt="Get the add-on for Firefox" height="48"></a>
- **SSO and audit.** OIDC sign-in, personal access tokens, and an audit log of
  admin and user actions.
- **API first.** Everything the console does is a REST call under `/api/v1`,
  with an OpenAPI spec and a generated Python SDK.

## Screenshots

<table>
  <tr>
    <td width="50%"><img alt="Default-deny egress" src="https://github.com/user-attachments/assets/ce18508c-7cdb-43fb-8356-ca0bb0b77e05" /><p align="center">Default-deny egress</p></td>
    <td width="50%"><img alt="Keys never touch the VM" src="https://github.com/user-attachments/assets/431f2dc6-9c47-42b5-aa8f-1138a207c832" /><p align="center">Keys never touch the VM</p></td>
  </tr>
  <tr>
    <td><img alt="Agents" src="https://github.com/user-attachments/assets/cfd0f5f2-d40a-4694-982a-455500ad36d6" /><p align="center">Agents</p></td>
    <td><img alt="Desktop in the browser" src="https://github.com/user-attachments/assets/93411aa9-1d68-4363-b9d8-cefc10f730cc" /><p align="center">Desktop in the browser</p></td>
  </tr>
  <tr>
    <td><img alt="Access" src="https://github.com/user-attachments/assets/0d44ae90-c183-4182-9440-9c0630437f0c" /><p align="center">Access</p></td>
    <td><img alt="Custom kernels" src="https://github.com/user-attachments/assets/858b3959-af18-4536-8938-f438fb8f3ea5" /><p align="center">Custom kernels</p></td>
  </tr>
</table>

## Tech Stack

| Layer | Technology |
| --- | --- |
| Control plane | Go, single binary with the console embedded |
| Console | Nuxt 4 (SPA), Vue 3.5, TypeScript, Tailwind CSS v4 |
| Website | Nuxt 4, prerendered with SSR |
| Database | PostgreSQL 18, ClickHouse for traffic and usage logs |
| Object storage | Any S3-compatible store (RustFS in the compose file) |
| Hosts | QEMU/KVM microVMs, `dclient`, `dproxy`, `dpipe`, Suricata, CoreDNS |
| Guest | In-tree Linux kernel, `dinit` as pid 1 |

## Configuration

### Environment Variables

Set in `control/.env`. [`control/.env.example`](control/.env.example) explains
each one in more detail.

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `APP_ENV` | No | `dev` | `prod` enforces password rules, Secure cookies and runs migrations on start |
| `DATABASE_URL` | Yes | | PostgreSQL connection string |
| `JWT_SECRET` | In prod | | Signing key for access tokens |
| `CONTROL_URL` | In prod | `http://localhost:1323` | Origin browsers reach the console on; also builds OIDC redirect URIs |
| `PROXY_AUTH_SECRET` | Yes | | At least 32 bytes, shared with every host's proxy. Or set `PROXY_AUTH_SECRET_FILE` |
| `API_HOST` / `API_PORT` | No | `0.0.0.0` / `1323` | Bind address |
| `ACCESS_TOKEN_EXPIRY_MINS` | No | `5` | Access token lifetime |
| `REFRESH_TOKEN_EXPIRY_DAYS` | No | `7` | Refresh token lifetime |
| `CLICKHOUSE_URL` | No | | Traffic and usage logs; disabled when unset |
| `S3_BUCKET` | No | | Bucket for kernels and OS images; uploads disabled when unset |
| `S3_ENDPOINT` | No | | Set for any store that is not AWS S3 |
| `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` | No | | Leave empty to use the default AWS chain |
| `LLM_KEY_ENCRYPTION_KEY` | No | | 32 random bytes, base64. Stored LLM keys are disabled when unset |

Keep every secret out of version control and in your secret manager.

### Integrations

- **GitHub**: a GitHub App or a personal access token, scoped per VM.
- **GitLab**: tokens injected by the host for clones and API calls.
- **LLM providers**: per-user or global keys, injected on the way out.
- **SSO**: any OIDC provider, configured under Admin → OIDC.

## Repository layout

```
.
├── control/          control plane: API, console, migrations, OpenAPI spec
│   ├── cmd/dclient/  host agent run on every qemu host
│   ├── web-client/   console SPA, embedded in the control binary
│   └── sdk/          generated Python SDK
├── backstage/
│   ├── dproxy/       accepts connections on hosts and edges
│   ├── dpipe/        holds connections across dproxy restarts
│   ├── intproxy/     injects integration credentials on egress
│   └── dinit/        guest init, pid 1 in every rootfs
├── website/          landing page, case studies and docs (prerendered Nuxt)
├── kernel/           in-tree guest kernel build
├── images/           guest and host rootfs images
├── nix-vms/          local VMs that act as qemu hosts for testing
└── terraform/        AWS VPC and EC2 for a deployment
```

## API

Every route lives under `/api/v1`. Interactive docs are served at `/docs` on
the console, and the spec at `/api/v1/openapi.json`. Scripts authenticate with
a personal access token (`dpat_…`) minted under Settings.

```sh
just sdk-python   # regenerate the Python SDK from the spec
```

## Contributing

This repo is very open to contributions! If you have an idea or improvement,
feel free to open an issue describing what you'd like rather than submitting
a pull request. We'll take it from there. :)

## License

[GNU Affero General Public License v3.0](LICENSE).

---

<a href="https://star-history.com/#getdummie/dummie&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=getdummie/dummie&type=Date&theme=dark">
    <img alt="Star history" src="https://api.star-history.com/svg?repos=getdummie/dummie&type=Date">
  </picture>
</a>
