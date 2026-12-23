{
  lib,
  pkgs,
  ...
}:
let
  chromiumBin = "${pkgs.chromium}/bin/chromium";

  chromeAliases = pkgs.runCommand "chrome-aliases" { } ''
    mkdir -p $out/bin
    for n in chrome chromium-browser google-chrome google-chrome-stable; do
      ln -s ${chromiumBin} $out/bin/$n
    done
  '';

  grdSetup = pkgs.writeShellScript "grd-setup" ''
    set -eu
    export PATH=${
      lib.makeBinPath [
        pkgs.gnome-remote-desktop
        pkgs.openssl
        pkgs.coreutils
      ]
    }:$PATH

    dir="$HOME/.local/share/gnome-remote-desktop"
    mkdir -p "$dir"
    if [ ! -f "$dir/tls.crt" ]; then
      openssl req -x509 -newkey rsa:4096 -nodes -days 3650 -subj "/CN=$(cat /proc/sys/kernel/hostname)" \
        -keyout "$dir/tls.key" -out "$dir/tls.crt" 2>/dev/null
      chmod 0600 "$dir/tls.key"
    fi

    g="grdctl --headless"
    $g rdp set-tls-cert "$dir/tls.crt"
    $g rdp set-tls-key "$dir/tls.key"
    $g rdp set-credentials dummie dummie
    $g rdp disable-view-only
    $g rdp set-port 3389
    # dpipe always dials :3389, so a daemon that quietly moved to another port would
    # just look like a dead guest.
    $g rdp disable-port-negotiation
    $g rdp enable
  '';

  # User units start outside a login, so they go through a login shell to pick up
  # the session environment (XDG_DATA_DIRS, gsettings schemas, PATH).
  inLoginShell = cmd: "${pkgs.bashInteractive}/bin/bash -lc ${lib.escapeShellArg "exec ${cmd}"}";
in
{
  system.stateVersion = "26.11";

  time.timeZone = "UTC";
  i18n.defaultLocale = "C.UTF-8";

  environment.systemPackages = with pkgs; [
    curl
    dnsutils
    tcpdump
    iputils
    inetutils
    mtr
    iproute2
    ethtool
    ncdu
    python3
    htop
    btop
    fuse3
    openssl
    neovim
    gnupg
    rsync
    lsof
    git
    file
    xsel
    jq
    zip
    unzip
    bc
    oath-toolkit
    fd
    ripgrep
    gnome-terminal
    chromium
    chromeAliases
    go-pinned
    bun
    bun-shims
    podman-compose
  ];

  fonts.packages = with pkgs; [
    noto-fonts
    noto-fonts-color-emoji
    liberation_ttf
  ];

  programs.firefox.enable = true;

  environment.sessionVariables = {
    CHROME_PATH = chromiumBin;
    CHROME_BIN = chromiumBin;
    PUPPETEER_EXECUTABLE_PATH = chromiumBin;
  };

  environment.extraInit = ''
    export PATH="$HOME/.bun/bin:$PATH"
    export DOCKER_HOST="unix://''${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/podman/podman.sock"
  '';

  virtualisation.podman = {
    enable = true;
    dockerCompat = true;
    defaultNetwork.settings.dns_enabled = true;
  };
  virtualisation.containers.registries.settings = {
    unqualified-search-registries = [ "docker.io" ];
    short-name-mode = "permissive";
  };
  environment.etc."containers/nodocker".text = "";
  systemd.user.sockets.podman.wantedBy = [ "sockets.target" ];

  environment.shellAliases = {
    d = "docker";
    dco = "docker compose";
    v = "nvim";
    gst = "git status";
    gp = "git push";
    gl = "git pull";
    ga = "git add";
    gd = "git diff";
    gb = "git branch";
  };

  programs.tmux = {
    enable = true;
    extraConfig = ''
      # Move between panes, vim style
      bind -r h select-pane -L
      bind -r j select-pane -D
      bind -r k select-pane -U
      bind -r l select-pane -R

      # Resize panes by 5 cells
      bind -r H resize-pane -L 5
      bind -r J resize-pane -D 5
      bind -r K resize-pane -U 5
      bind -r L resize-pane -R 5

      # Cycle through windows
      bind -r C-h previous-window
      bind -r C-l next-window

      # Copy mode with vi keys
      bind Enter copy-mode
      setw -g mode-keys vi
      bind -T copy-mode-vi v send -X begin-selection
      bind -T copy-mode-vi y send -X copy-selection-and-cancel

      # Time window for repeats, in ms (default 500)
      set -g repeat-time 300

      # Makes key presses feel snappier, especially in vim
      set -sg escape-time 10

      # Reload this config
      bind r source-file /etc/tmux.conf \; display-message "tmux.conf reloaded"

      # Splits open in the current pane's directory
      bind '"' split-window -v -c "#{pane_current_path}"
      bind %   split-window -h -c "#{pane_current_path}"
    '';
  };

  # Headless GNOME with gnome-remote-desktop in user mode, under the lingering
  # dummie user: no login screen and no handover redirect.
  services.desktopManager.gnome.enable = true;
  services.displayManager.gdm.enable = false;
  services.gnome.gnome-remote-desktop.enable = true;
  services.gnome.gnome-keyring.enable = lib.mkForce false;
  services.gnome.core-apps.enable = false;
  services.gnome.gnome-initial-setup.enable = false;
  services.avahi.enable = false;
  services.geoclue2.enable = false;
  hardware.bluetooth.enable = false;
  # The VM has no GPU: mutter renders surfaceless through mesa's llvmpipe, which
  # NixOS only provides via /run/opengl-driver (libgl1-mesa-dri in the Dockerfile).
  hardware.graphics.enable = true;
  systemd.services.gnome-remote-desktop.enable = false;

  services.pulseaudio.enable = false;
  security.rtkit.enable = true;
  services.pipewire = {
    enable = true;
    pulse.enable = true;
    wireplumber.enable = true;
    # The VM has no sound card. gnome-remote-desktop records this sink and sends
    # it to the RDP client.
    extraConfig.pipewire."90-virtual-sink"."context.objects" = [
      {
        factory = "adapter";
        args = {
          "factory.name" = "support.null-audio-sink";
          "node.name" = "rdp-sink";
          "node.description" = "Remote desktop audio";
          "media.class" = "Audio/Sink";
          "audio.position" = [
            "FL"
            "FR"
          ];
        };
      }
    ];
  };

  systemd.user.services.dummie-gnome-shell = {
    description = "Headless GNOME Shell";
    requires = [
      "pipewire.service"
      "wireplumber.service"
    ];
    after = [
      "pipewire.service"
      "wireplumber.service"
    ];
    wantedBy = [ "default.target" ];
    serviceConfig = {
      Type = "dbus";
      BusName = "org.gnome.Mutter.RemoteDesktop";
      ExecStart = inLoginShell "${pkgs.gnome-shell}/bin/gnome-shell --headless";
      Restart = "on-failure";
      RestartSec = 10;
    };
  };

  systemd.user.services.dummie-remote-desktop = {
    description = "GNOME Remote Desktop (headless, user mode)";
    requires = [ "dummie-gnome-shell.service" ];
    after = [ "dummie-gnome-shell.service" ];
    partOf = [ "dummie-gnome-shell.service" ];
    wantedBy = [ "default.target" ];
    serviceConfig = {
      ExecStartPre = grdSetup;
      ExecStart = inLoginShell "${pkgs.gnome-remote-desktop}/libexec/gnome-remote-desktop-daemon --headless";
      Restart = "on-failure";
      RestartSec = 2;
    };
  };

  # pi is not in nixpkgs and a nix build has no network, so it is installed into
  # ~/.bun on first login instead, the same place the Dockerfile put it.
  systemd.user.services.dummie-pi-install = {
    description = "Install the pi coding agent";
    wantedBy = [ "default.target" ];
    unitConfig = {
      ConditionUser = "dummie";
      ConditionPathExists = "!%h/.bun/bin/pi";
    };
    serviceConfig = {
      Type = "oneshot";
      ExecStart = inLoginShell "${pkgs.bun}/bin/bun install -g @earendil-works/pi-coding-agent";
      Restart = "on-failure";
      RestartSec = 30;
    };
  };

  nix.gc = {
    automatic = true;
    dates = "weekly";
    options = "--delete-older-than 14d";
  };
  nix.settings.auto-optimise-store = true;
}
