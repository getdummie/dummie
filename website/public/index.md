# dummie: Self-Hosted MicroVM Sandboxes for Untrusted and AI Code

dummie gives you your own computer in the cloud. Ready in seconds, sealed off from everything else, and yours for as long as you need. It is open source (AGPL-3.0) and self-hostable end to end.

- **Fast:** a microVM with a stripped, in-tree kernel boots in seconds and answers SSH.
- **Safe:** network and hypervisor isolated. Its own kernel, behind a hardware boundary.
- **Yours:** run it on your own KVM hosts, or sign in to a hosted console.

- Console: [https://console-url.invalid/signin](https://console-url.invalid/signin)
- Source: [github.com/getdummie/dummie](https://github.com/getdummie/dummie) (AGPL-3.0)
- API reference: [https://console-url.invalid/docs](https://console-url.invalid/docs)
- Architecture: [https://www.dummie.dev/architecture.md](https://www.dummie.dev/architecture.md)

## How it works

1. **Isolation.** Your machine is a real VM, not a container. There is no shared filesystem and no shared process list.
2. **Network.** A machine talks to nothing until you say so. Every attempt is logged, allowed or blocked.
3. **Keys never touch the VM.** Clone a private repo or call ChatGPT and Claude from inside the machine. The credential is added on the way out, by the host.
4. **Upgrades don't drop you.** `dpipe` owns the connection, not `dproxy`. Shipping a new `dproxy` disconnects nobody.

## What it's for

- **Web development:** build on a machine that isn't your laptop.
- **Malware analysis:** open something risky, watch what it reaches for, then delete the machine.
- **Sandboxed evaluation:** let your agent run the code it just wrote.
- **Demos:** share what you made as a link. It opens in any browser.
- **Desktops:** a full desktop, right in your browser.
- **Anything else:** it's a computer. Size it and use it however you like.

## FAQ

### What is dummie?

dummie gives you your own computer in the cloud. Each one is a microVM with its own kernel, filesystem and network stack. It boots in seconds, reaches only the destinations you allow, and is yours until you delete it.

### How is a dummie machine different from a container?

A container shares the host's kernel. A dummie machine is a real virtual machine with its own kernel behind a hardware boundary, with no shared filesystem and no shared process list, so code you did not write has nothing to escape into.

### How does network access work?

A machine talks to nothing until you say so. You allow the domains and ports it may reach, and every connection attempt is logged as allowed or blocked.

### Can a machine use my GitHub token or LLM API keys?

Yes, without ever holding them. Clone a private repo or call ChatGPT and Claude from inside the machine: the host adds the credential to the request on the way out, so the key never touches the VM.

### What can I use it for?

Web development on a machine that isn't your laptop, malware analysis, running code an AI agent just wrote, sharing demos as a link, and full desktops in the browser. It's a computer, so size it and use it however you like.

### Can I self-host dummie?

Yes. dummie is open source under AGPL-3.0 and self-hostable end to end: a control plane you run once, backed by PostgreSQL, ClickHouse and an S3-compatible store, plus any number of KVM hosts running dclient.

### Is there an API?

Yes. Machines can be created and driven over a REST API under /api/v1, with an OpenAPI spec and a generated Python SDK. Scripts authenticate with a personal access token minted under Settings in the console.
