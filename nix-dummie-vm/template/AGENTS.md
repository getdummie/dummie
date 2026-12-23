# This VM's NixOS configuration

This directory is the whole system configuration of a dummie VM. Apply changes
with:

```
sudo nixos-rebuild switch --flake ~/nixos#dummie
```

Always pass `#dummie`: the hostname comes from DHCP and does not match it.

## Do not touch the dummie module

`flake.nix` imports `dummie.nixosModules.default`. That module is what makes the
VM reachable and bootable on dummie. Never remove the import, never override its
settings (with `lib.mkForce` or otherwise), and never re-implement them here.
It owns:

- the bootloader (systemd-boot, no EFI variables), the disk layout and the
  serial console
- networking: systemd-networkd with DHCP, systemd-resolved, and the hostname
- sshd, which the dummie console uses to reach the VM
- the `dummie` user, its sudo rights, subuids and lingering
- `dinit-setup`, which writes `~/.ssh/authorized_keys` and `~/.gitconfig`, and
  the `/sbin/dinit` link used by the agent tab

The module checks this when the configuration is evaluated. If a rebuild fails
with a `dummie:` assertion, undo the change that caused it rather than working
around the assertion.

Do not manage `~/.ssh/authorized_keys` or `~/.gitconfig` from nix: dinit writes
them on every boot and would fight with it.

## Everything else is yours

`configuration.nix` is the starting point: tools, the headless GNOME desktop
served over RDP, podman behind the docker CLI, and the shell setup. Change it
freely. Keep the RDP credentials in `grd-setup` as they are, or the console's
desktop tab cannot log in.

## Notes

- Network access is restricted; `nix` needs `cache.nixos.org`,
  `channels.nixos.org`, `github.com`, `api.github.com`, `codeload.github.com`,
  `objects.githubusercontent.com` and `proxy.golang.org` (dinit's Go modules)
  allowed for this VM. A fetch that hangs or fails to resolve usually means
  one of them is not.
- `dummie` follows the `main` branch; `flake.lock` pins the commit it was at
  on the first rebuild. `nix flake update nixpkgs` moves only nixpkgs,
  `nix flake update dummie` takes the latest module, and plain
  `nix flake update` moves both.
- If you `git init` this directory, `git add` new files before rebuilding: a flake
  in a git repository only sees tracked files.
