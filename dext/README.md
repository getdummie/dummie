# dummie browser extension

A Chrome side panel that talks to the coding agent on one of your dummie VMs, with your browser as its context.

1. First run asks for the dummie URL (the console's address).
2. Sign in with a password, or with SSO, which finishes in a new tab.
3. Pick a VM, a harness (pi, claude, codex, opencode, gemini), a model and an effort, then chat.

Every message carries the active tab's url, title and selection. The agent can also call browser tools when it needs more. dinit registers these with every harness as the `dummie_browser` MCP server:

| tool | what it does |
| --- | --- |
| `tabs` | list open tabs |
| `page` | url, title, selection and visible text, in parts |
| `html` | save a page's (or an element's) HTML as a file in the VM |
| `screenshot` | capture the visible part of a tab |
| `query` | find elements by CSS selector |
| `scroll` | scroll to an element or by pixels |
| `navigate`, `click`, `type` | act on the page; each needs your approval in the panel unless "Ask before browser actions" is off |

The chain is: agent → `dinit agent browser-mcp` (stdio) → agent daemon → this panel's agent socket → the tab. The reply comes back the same way. The daemon asks the panel that last sent a prompt.

## Develop

```sh
bun install
bun run dev        # or: podman compose up
bun run build      # .output/chrome-mv3
```

The UI uses shadcn-vue components from `components/ui` (see `components.json`).

`lib/agentChat.ts`, `lib/harness/*` and `lib/markdown.ts` are copies from `control/web-client/app/lib`. The dev container mounts only this directory, so they can't be imported from there. Keep them in step.
