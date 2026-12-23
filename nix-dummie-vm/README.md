# nix-dummie-vm

NixOS guests for dummie. Unlike the docker-built images, these boot from their
own disk (q35, UEFI, systemd-boot), so the kernel belongs to the guest and
`nixos-rebuild switch` works inside the VM.

## Layout

- `module/` — `nixosModules.default`, the platform contract: boot, disk layout,
  serial console, DHCP networking, sshd, the `dummie` user, `dinit-setup` and
  `/sbin/dinit`. It asserts that a user config has not overridden any of it.
- `template/` — the base config, modelled on `images/dubuntu-desktop`. It is
  seeded into `/home/dummie/nixos` on first boot, with an `AGENTS.md` and a
  `flake.lock` pinned to the nixpkgs the image was built from.
- `overlays/` — `dinit` (built from `backstage/dinit`), `go-pinned` and the bun
  shims.

## Building

```
nix build ./nix-dummie-vm#images.x86_64-linux   # result/nixos.qcow2
nix build ./nix-dummie-vm#dinit
```

`pkgs/dinit.nix` pins `vendorHash`; when `backstage/dinit/go.sum` changes, set it to
`lib.fakeHash` and the next build prints the new one.

## What the VM gets from dclient

- Address, gateway, DNS and hostname over DHCP.
- The git identity and the host's dpipe key over fw_cfg, as
  `opt/dummie/params`, which `dinit setup` writes into `~/.gitconfig` and
  `~/.ssh/authorized_keys`.
- OVMF as firmware. No EFI variables are kept: systemd-boot is installed at the
  removable-media path.

## Running it on dummie

1. Upload `result/nixos.qcow2` under admin → OS images → Upload file. The
   server recognises a qcow2 by its header and records it as a `disk` image
   whose user is `dummie`.
2. Create a VM from it. No kernel is picked and init scripts are not
   available. On FSx the first VM from the image waits while the host converts
   the qcow2 into a golden volume; later ones are clones of it.
3. Allow what nix fetches from. A destination group with these covers
   `nixos-rebuild` and `nix flake update`:
   - `cache.nixos.org`, `channels.nixos.org`
   - `github.com`, `api.github.com`, `codeload.github.com`,
     `objects.githubusercontent.com`
   - `proxy.golang.org`, since dinit is built from source during a rebuild

The image is a few GB, so the control server's `KERNEL_MAX_UPLOAD_MIB`
(default 2048) may need raising.
