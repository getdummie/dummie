# dummie architecture: control plane, QEMU hosts and microVMs

dummie splits into a control plane you run once and a fleet of hosts that boot the machines. Everything a user or an SDK talks to is the control plane; everything that touches virtualisation happens on a host.

## The control plane

`control` is a single Go binary. The HTTP API (`/api/v1`), the web console, the OpenAPI document and the database migrations are embedded in it. It keeps users, tokens and VM records in PostgreSQL, event history in ClickHouse, and user artifacts in an S3-compatible store. It never runs a guest itself: it records what should exist and hosts reconcile toward it.

## The hosts

Each QEMU host runs `dclient`, which registers with the control plane and manages the local services a machine needs:

- **dproxy** terminates the incoming connection for a guest and hands the file descriptor to `dpipe`.
- **dpipe** holds that connection open, so a `dproxy` restart or crash does not drop a live session.
- **Suricata** watches guest network traffic. Egress policy is enforced per machine.
- **CoreDNS** resolves names for guests according to the same policy.

## The microVMs

A machine is a microVM with its own kernel, not a container. The kernel is built in-tree and stripped to what a short-lived guest needs, which keeps cold boot fast. Root filesystems come from ordinary OCI images. `dinit` runs as pid 1 inside every guest.

## Things the diagram does not say

- **Upgrades do not drop SSH.** `dpipe` owns the file descriptor, not `dproxy`, so shipping a new `dproxy` disconnects nobody.
- **Guests do not need any credentials.** Credentials are injected into outgoing requests by the host, so guest VMs operate without any keys on them.
- **Restarts do not disconnect anyone.** Every component except the microVMs themselves can be restarted without affecting workloads running on the VM.

- HTML version: https://www.dummie.dev/architecture
- Source: https://github.com/getdummie/dummie
