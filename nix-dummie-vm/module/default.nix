{ version, nixpkgsLock }:
{
  config,
  lib,
  pkgs,
  modulesPath,
  ...
}:
let
  user = "dummie";
  home = "/home/${user}";
  aarch64 = pkgs.stdenv.hostPlatform.isAarch64;
  serial = if aarch64 then "ttyAMA0" else "ttyS0";
  consoleParam = "console=${serial},115200n8";

  lockFile = builtins.toJSON {
    nodes = {
      nixpkgs = {
        locked = nixpkgsLock // {
          owner = "NixOS";
          repo = "nixpkgs";
          type = "github";
        };
        original = {
          owner = "NixOS";
          ref = "nixos-unstable";
          repo = "nixpkgs";
          type = "github";
        };
      };
      root.inputs.nixpkgs = "nixpkgs";
    };
    root = "root";
    version = 7;
  };

  seed = pkgs.runCommand "dummie-nixos-config" { } ''
    mkdir -p $out
    cp ${../template/configuration.nix} $out/configuration.nix
    cp ${../template/AGENTS.md} $out/AGENTS.md
    substitute ${../template/flake.nix} $out/flake.nix --subst-var-by version ${version} --subst-var-by system ${pkgs.stdenv.hostPlatform.system}
    ${lib.optionalString (nixpkgsLock != { }) "cp ${pkgs.writeText "flake.lock" lockFile} $out/flake.lock"}
  '';

  must = assertion: message: {
    inherit assertion;
    message = "dummie: ${message} (see AGENTS.md)";
  };
in
{
  imports = [ "${modulesPath}/profiles/qemu-guest.nix" ];

  nixpkgs.overlays = [ (import ../overlays { inherit version; }) ];

  boot.loader.systemd-boot.enable = true;
  boot.loader.efi.canTouchEfiVariables = false;
  boot.loader.timeout = lib.mkDefault 1;
  boot.kernelParams = [
    "console=tty0"
    consoleParam
  ];
  boot.kernelModules = [
    "qemu_fw_cfg"
    "pvpanic"
    "pvpanic_mmio"
    "pvpanic_pci"
  ];
  boot.growPartition = true;

  fileSystems."/" = {
    device = "/dev/disk/by-label/nixos";
    fsType = "ext4";
    autoResize = true;
  };
  fileSystems."/boot" = {
    device = "/dev/disk/by-label/ESP";
    fsType = "vfat";
    options = [ "umask=0077" ];
  };

  networking.useNetworkd = true;
  networking.useDHCP = false;
  networking.hostName = "";
  networking.firewall.enable = lib.mkDefault false;
  networking.networkmanager.enable = false;

  systemd.network.enable = true;
  systemd.network.networks."10-dummie" = {
    matchConfig.Type = "ether";
    networkConfig = {
      DHCP = "ipv4";
      IPv6AcceptRA = false;
      LinkLocalAddressing = "no";
    };
    dhcpV4Config = {
      UseHostname = true;
      UseDNS = true;
      ClientIdentifier = "mac";
    };
    linkConfig.RequiredForOnline = "routable";
  };

  services.resolved = {
    enable = true;
    settings.Resolve = {
      FallbackDNS = [ ];
      LLMNR = false;
      MulticastDNS = false;
    };
  };

  services.openssh.enable = true;

  users.groups.${user}.gid = 1000;
  users.users.${user} = {
    isNormalUser = true;
    uid = 1000;
    group = user;
    inherit home;
    extraGroups = [ "wheel" ];
    initialPassword = user;
    linger = true;
    autoSubUidGidRange = true;
  };
  security.sudo.wheelNeedsPassword = false;

  nix.settings = {
    experimental-features = [
      "nix-command"
      "flakes"
    ];
    trusted-users = [
      "root"
      user
    ];
  };

  environment.systemPackages = [ pkgs.dinit ];

  systemd.tmpfiles.rules = [
    "d /sbin 0755 root root -"
    "L+ /sbin/dinit - - - - ${pkgs.dinit}/bin/dinit"
  ];

  # dclient hands per-VM values (git identity, the dpipe key) over fw_cfg;
  # dinit writes them into the user's home, so nix never manages those files.
  systemd.services.dinit-setup = {
    description = "Apply dummie's per-VM settings";
    wantedBy = [ "multi-user.target" ];
    after = [
      "local-fs.target"
      "systemd-tmpfiles-setup.service"
      "systemd-modules-load.service"
    ];
    path = [ pkgs.git ];
    before = [
      "sshd.service"
      "systemd-user-sessions.service"
    ];
    serviceConfig = {
      Type = "oneshot";
      RemainAfterExit = true;
      ExecStart = "${pkgs.dinit}/bin/dinit setup --user ${user}";
    };
  };

  systemd.services.dummie-seed-config = {
    description = "Seed the editable NixOS config into ${home}/nixos";
    wantedBy = [ "multi-user.target" ];
    after = [ "local-fs.target" ];
    unitConfig.ConditionPathExists = "!${home}/nixos";
    serviceConfig.Type = "oneshot";
    script = ''
      cp -rT --no-preserve=mode ${seed} ${home}/nixos
      chown -R ${user}:${user} ${home}/nixos
    '';
  };

  assertions = [
    (must config.users.users.${user}.isNormalUser "the `${user}` user must stay a normal user")
    (must config.services.openssh.enable "sshd must stay enabled; the console reaches the VM over ssh")
    (must config.networking.useNetworkd "networking must stay on systemd-networkd")
    (must (!config.networking.networkmanager.enable) "NetworkManager would fight networkd for the interface")
    (must (config.networking.hostName == "") "the hostname comes from DHCP; leave networking.hostName empty")
    (must config.services.resolved.enable "systemd-resolved must stay enabled")
    (must (
      config.boot.loader.systemd-boot.enable && !config.boot.loader.grub.enable
    ) "the VM boots with systemd-boot")
    (must (!config.boot.loader.efi.canTouchEfiVariables) "the VM has no persistent EFI variables")
    (must (
      config.fileSystems."/".device == "/dev/disk/by-label/nixos"
      && config.fileSystems ? "/boot"
      && config.fileSystems."/boot".device == "/dev/disk/by-label/ESP"
    ) "the root and boot filesystems are fixed by the disk image")
    (must (lib.elem consoleParam config.boot.kernelParams) "the serial console must stay on ${serial}")
    (must config.systemd.services.dinit-setup.enable "dinit-setup must stay enabled")
  ];

  system.build.dummieImage = import "${modulesPath}/../lib/make-disk-image.nix" {
    inherit config lib pkgs;
    name = "dummie-nixos-${version}";
    baseName = "nixos";
    format = "qcow2-compressed";
    partitionTableType = "efi";
    diskSize = "auto";
    additionalSpace = "512M";
    bootSize = "512M";
    installBootLoader = true;
    touchEFIVars = false;
    copyChannel = false;
    label = "nixos";
  };
}
