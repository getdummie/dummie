# intproxy

A non-transparent proxy for integrations. Each integration answers on its own
name under `*.<label>.<tld>` — `github.int.<tld>` today — and the credential is
added on the upstream leg, so it never reaches the client.

A client runs:

```
git clone https://github.int.<tld>/<owner>/<repo>.git
```

It runs two ways, and the difference is where the credential and the rules
live. Everything else is shared.

| | broker mode | local mode |
|---|---|---|
| credential | none held; asks a unix socket per request | held here, from a file or the environment |
| policy | none held; the socket's server decides | a static list in this config |
| a grant | next request | next request |
| a revocation | within `credential.max_age` | `SIGHUP`, then next request |
| a compromise here | lets an attacker mint tokens for attached clients | exposes the tokens themselves |

Broker mode is what a managed fleet uses. Local mode is what makes this thing
standalone: a config file and a token, nothing else.

## Layout

```
internal/credential/   Source, the cache, the broker and static sources
internal/integration/  the Integration interface and the registry
  github/              everything github-shaped
internal/policy/       local-mode rules
internal/intproxy/     bind, tls, host routing, identity, proxying
```

The core knows nothing about github. Adding an integration means implementing
`integration.Integration`, registering it, and adding it to
`internal/integration/all` — no core config fields, no core code.

## Identity

The client is identified by `RemoteAddr`. Nothing else.

In a managed fleet that is trustworthy because the nftables ruleset `dclient`
installs drops any packet from a tap whose source address is not the exact
(tap, address) pair it allocated. Nothing there may weaken that rule.

Standing alone, it is only as good as the network the proxy sits on, and one
address is one client: two people on the same host share whatever credential
that address maps to. There is no way around that within source-IP identity.

## Listening alongside another process

`dproxy` binds `0.0.0.0:443` with `SO_REUSEADDR` and `SO_REUSEPORT`. `intproxy`
binds `10.64.255.254:443` with the same two plus `IP_FREEBIND`.

1. **With `reuseport` on, the listen address must be concrete.** `Validate`
   rejects a wildcard for that reason. A wildcard would collide with `dproxy`
   instead of coexisting with it. Standing alone there is nothing to share the
   port with, so `reuseport` is off and a wildcard is perfectly ordinary.
2. **The two sockets are not a reuseport group.** A group requires identical
   bind addresses, so there is no load balancing between them: the kernel
   scores the specific-address match above the wildcard and every connection to
   `10.64.255.254:443` arrives here. `SO_REUSEPORT` is present only to make the
   second bind legal, and both processes running as root satisfies its same-uid
   requirement.

`IP_FREEBIND` removes any startup ordering: the bind succeeds whether or not
the address exists yet.

## Credentials

`credential.Scope` — integration, client address, credential name, resource,
write — is both what a source is asked for and the cache key. Any field that
changes which token comes back has to be in it.

`credential.Cache` wraps every source: single-flight, renewal
`credential.token_skew` before expiry, and **denials are never cached**, so a
repository attached a second ago works on the very next request. A token with
no expiry is static and never re-fetched.

Grants are the other half, and they need their own bound. Nothing pushes a
revocation here, so a cached grant is a cached *authorization*: held to token
expiry it would keep working for the life of the token, which for a github
installation token is an hour. `credential.max_age` caps how long one is reused
before the source is asked again, so revocation bites within that long. Asking
again is cheap — the control server re-runs the decision against its own tables
and usually answers from its installation-token cache without touching github.

### Broker mode

`intproxy` asks `dclient` over a unix socket, and `dclient` relays to the
control server with the host's own bearer token. That token is the host's whole
identity — it can create and destroy VMs — so keeping it in `dclient` means a
compromise of `intproxy` buys only the ability to mint repo-scoped tokens for
clients that are already attached.

The pushed config carries no policy at all, so no push and no restart is needed
to change who may reach what, and a stale *copy* of the rules cannot exist.
Attaching takes effect on the very next request, because denials are not cached.
Detaching takes effect within `credential.max_age`, because a grant already
handed out is cached for that long — see Credentials above.

### Local mode

The operator configures tokens per integration, either one or a named map so
each client brings its own. They are read from a file (refused if group or
other can read it) or from the environment, never inline in the config.

An installation token is minted per request and scoped to exactly the repo and
permission the route needs, so github enforces the policy itself. A personal
access token is not: it carries whatever scope it was created with, and this
proxy's routing is the only thing narrowing it. **Prefer fine-grained tokens** —
then the token's scope and the rules below reinforce each other instead of one
carrying all the weight. A client with no `read`/`write` lists forwards
everything and lets github decide, which is the right shape for one.

`auth.kind` accepts `token` today. App authentication is the obvious next
source and slots in behind the same interface.

## Policy (local mode only)

First client whose `source` contains the address wins, so order from most
specific to least. No match is a refusal, logged with the address so the first
"why doesn't this work" takes seconds.

- `read` and `write` are globs over the resource. Write access implies read, so
  a repo listed only under `write` is still clonable.
- Both lists empty forwards everything; the token's own scope is the boundary.
- `unscoped` allows requests that name no resource — graphql, and REST outside
  `/repos/…`. They cannot be authorized per resource, so they get a token that
  covers everything the client may reach. Off unless asked for.
- Matching is case-insensitive, because github treats owner and repo names that
  way and a pattern that worked in only one casing would be a trap.

## Request shapes (github)

| inbound | upstream |
|---|---|
| `GET /{owner}/{repo}[.git]/info/refs?service=git-upload-pack` | `github.com`, read |
| `GET /{owner}/{repo}[.git]/info/refs?service=git-receive-pack` | `github.com`, write |
| `POST /{owner}/{repo}[.git]/git-upload-pack` | `github.com`, read |
| `POST /{owner}/{repo}[.git]/git-receive-pack` | `github.com`, write |
| `/api/v3/repos/{owner}/{repo}/…` | `api.github.com/repos/…`, write on non-GET |
| `/api/v3/…` | `api.github.com/…`, unscoped |
| `/api/graphql`, `/api/v3/graphql` | `api.github.com/graphql`, unscoped |

`gh` treats any host that is not `github.com` as GitHub Enterprise Server, which
is why REST arrives under `/api/v3` and GraphQL at `/api/graphql`. That is the
whole reason `GH_HOST=github.int.<tld>` works with nothing else configured:

```
export GH_HOST=github.int.<tld>
export GH_ENTERPRISE_TOKEN=unused
```

A bare `/repos/…` at the root is deliberately not accepted: `/` is the git
namespace, and `owner=repos` would be ambiguous.

Owner and repo names are validated and **rejected** rather than cleaned. That is
the path-traversal guard.

## Request shapes (llm)

| inbound | upstream |
|---|---|
| `GET /v1/models` | answered by the broker (`POST /v1/llm/models`), not proxied |
| `POST /v1/chat/completions` | `<upstream>/chat/completions`, OpenAI shape |
| `POST /v1/messages` | `<upstream>/v1/messages`, Anthropic shape |
| `POST /v1/responses` | `<upstream>/responses`, OpenAI Responses shape (chatgpt subscriptions) |

The body's `model` is `<provider>/<model>` for the caller's own key and
`<provider>@global/<model>` for the shared one. The prefix is stripped before the
body goes upstream and becomes the scope's resource, `<source>/<openai|anthropic|responses>`.
The broker answers with the key and the https base URL it belongs to, since one
provider can have several (z.ai's pay-as-you-go api and its coding plan). Broker
mode only: a local token has no way to name its upstream.

`X-Api-Key`, `Api-Key` and `Chatgpt-Account-Id` are stripped along with
`Authorization`, so a guest's own key never reaches the upstream.

A chatgpt subscription's token comes with an `account`. When one is set it goes
upstream as `Chatgpt-Account-Id`, along with `OpenAI-Beta: responses=experimental`
and `Originator: codex_cli_rs`, which the codex backend expects. The token expires,
so the broker sends `expires_at` and refreshes it itself.

The codex backend is stricter than the public Responses api, so its bodies are
reshaped: a string `input` becomes one user message, `store` is forced false,
`max_output_tokens` is dropped, and
with no `instructions` the leading system/developer messages move into them.

An upstream 4xx/5xx is logged with the first 2 KiB of its body, since some
clients show only the status.

### Usage

When the broker's answer carries a `meter`, the response is metered: its usage
is read off the body as it streams to the client, never buffered ahead of it,
and one line goes to stdout when the body closes:

```
intproxyusage {"ts":…,"meter":…,"integration":"llm","status":200,"duration_ms":…,"model":…,"input_tokens":…,"output_tokens":…,"cache_read_tokens":…,"cache_write_tokens":…}
```

`input_tokens` excludes cached tokens in every api, including the Responses
api's `response.completed` event. The meter is opaque here;
the control server sets it only for global keys. `Accept-Encoding` is dropped
upstream so the body stays readable, and a global OpenAI stream gets
`stream_options.include_usage` unless the client set `stream_options` itself.

## Request shapes (info)

Nothing is proxied: every request is relayed to the broker (`POST /v1/info`)
with the caller's address, method, path and query, and the broker's answer is
passed back with its status. Broker mode only.

| inbound | answered with |
|---|---|
| `GET /` | the routes this vm can read |
| `GET /<route>` | that read-only control api route, `/vms/self/...` for the vm itself |
| `POST /mcp` | the same routes as MCP tools; the JSON body is relayed too, up to 1 MiB |

Which routes exist, and that they only ever read, is the control server's
decision: it answers as the vm's owner, from an allowlist.

## Request shapes (http, user proxies)

An integration of kind `http` is a family: named `u`, it answers for every
`<proxy>-u.<label>.<tld>` that no exact name claims, so a built-in always wins.
`<proxy>` is the scope's resource. The broker answers with the target base URL
(`http` or `https`), the methods allowed, the headers to set and whether to skip
certificate verification. Broker mode only.

| inbound | upstream |
|---|---|
| `<method> /<path>?<query>` | `<target><cleaned path>?<query as sent>`, 405 unless `<method>` is allowed |

The path is cleaned so the target's base path is a floor. The configured headers
are set after the usual stripping, so they override the client's. The upstream
is the owner's choice, so its 401s and error bodies pass through untouched.

Every dial is checked on the resolved address: loopback, link-local (so the
metadata service), unspecified, multicast, the host's own interface addresses
and the integration's `deny` prefixes are refused. The control server denies the
vm pool, which keeps a guest from reaching another guest or this proxy through
it.

## Header handling

Every inbound `Authorization`, `Cookie`, `Proxy-Authorization`, `Forwarded`,
`X-Forwarded-*` and `X-Real-Ip` is deleted before our own credential is set. A
client may well have a real `GH_TOKEN`; forwarding it would be a credential
exfiltration path, and honouring it would bypass the authorization model
entirely. Nothing forwarded-ish is sent outbound either — github has no business
learning a client's internal address.

`Git-Protocol` is passed through, because git's v2 protocol negotiation needs it.

On the way back, `Link` and `Location` are rewritten from `api.github.com` and
`github.com` to this host. The `Link` rewrite is mandatory, not cosmetic: `gh`
follows it for pagination, and an unrewritten link points at a host the client
cannot reach and carries no credential, so any paginated call would silently
truncate at page one.

Response **bodies** are not rewritten, so API fields like `clone_url` and
`html_url` still name `github.com`. Known limitation.

## Refusals

Never a 401. `git` reacts to a 401 by prompting for credentials, which is
exactly the confusing outcome this feature exists to avoid. Denials are 403,
rendered three ways so each client shows the reason to the person reading it:
plain text for git, GitHub's `{"message": …}` shape for `gh`, and
`{"errors": […]}` for GraphQL.

That includes a 401 **from upstream**, which is about this proxy's credential
and not the caller's. It is replaced wholesale — headers included, so
`WWW-Authenticate` cannot leak through and cause the same prompt — with a 403
saying whose credential failed. Rare with a minted token; the normal failure
with a personal access token, which expires or gets revoked and cannot renew
itself.

## Timeouts

There is no read or write timeout on the server and no total timeout on the
upstream transport. A clone of a large repository is one long request in each
direction, and any wall-clock deadline would cut it off mid-packfile. Only
header deadlines are set.

A `SIGHUP` reloads the certificate and, in local mode, the policy, so neither a
renewal nor a rule change needs a restart that would kill in-flight clones.
