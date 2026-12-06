ARG BUN_VERSION=latest

FROM docker.io/oven/bun:${BUN_VERSION} AS bun

FROM ubuntu:26.04

ENV DEBIAN_FRONTEND=noninteractive

RUN set -ex \
  && apt update \
  && apt install -y \
    systemd \
    systemd-sysv \
    systemd-resolved \
    sudo \
    curl \
    dnsutils \
    tcpdump \
    iputils-ping \
    telnet \
    mtr \
    iproute2 \
    openssh-server \
    ethtool \
    ncdu \
    python3 \
    htop \
    btop \
    dbus-user-session \
    gnome-session \
    gnome-shell \
    gnome-terminal \
    gnome-remote-desktop \
    pipewire \
    pipewire-pulse \
    wireplumber \
    fuse3 \
    libgl1-mesa-dri \
    openssl \
    neovim \
    gnupg \
    ca-certificates \
    fonts-noto-color-emoji \
    fonts-noto-core \
    fonts-symbola \
    fonts-indic \
    fonts-liberation \
    udev \
    rsync \
    lsof \
    tmux \
    git \
    file \
    xsel \
    jq \
    zip \
    unzip \
    bc \
    oathtool \
    fd-find \
    ripgrep \
    libatomic1 \
    debian-archive-keyring \
    podman \
    podman-docker \
    uidmap \
    passt \
    podman-compose \
  && fc-cache -f \
  && apt clean \
  && rm -rf /var/lib/apt/lists/*

# Ubuntu's firefox deb is a stub that shells out to snap, so firefox comes from
# Mozilla's own apt repo instead, pinned above the stub.
RUN set -ex \
  && install -d -m 0755 /etc/apt/keyrings \
  && curl -fsSL https://packages.mozilla.org/apt/repo-signing-key.gpg \
       -o /etc/apt/keyrings/packages.mozilla.org.asc \
  && gpg -n -q --homedir "$(mktemp -d)" --import --import-options import-show \
       /etc/apt/keyrings/packages.mozilla.org.asc \
     | grep -q 35BAA0B33E9EB396F59CA838C0BA5CE6DC6315A3 \
  && echo "deb [signed-by=/etc/apt/keyrings/packages.mozilla.org.asc] https://packages.mozilla.org/apt mozilla main" \
       > /etc/apt/sources.list.d/mozilla.list \
  && printf 'Package: firefox*\nPin: origin packages.mozilla.org\nPin-Priority: 1000\n' \
       > /etc/apt/preferences.d/mozilla \
  && apt update \
  && apt install -y firefox \
  && apt policy firefox | grep -q packages.mozilla.org \
  && apt clean \
  && rm -rf /var/lib/apt/lists/*

# Ubuntu's chromium is a snap stub too; Debian's is real. Everything else from
# Debian sits at priority 1 so it only fills deps Ubuntu doesn't have.
RUN set -ex \
  && k=/usr/share/keyrings/debian-archive-keyring.gpg \
  && printf 'deb [signed-by=%s] https://deb.debian.org/debian trixie main\ndeb [signed-by=%s] https://deb.debian.org/debian-security trixie-security main\n' "$k" "$k" \
       > /etc/apt/sources.list.d/debian.list \
  && printf 'Package: *\nPin: release o=Debian\nPin-Priority: 1\n\nPackage: chromium*\nPin: release o=Debian\nPin-Priority: 1000\n' \
       > /etc/apt/preferences.d/debian-chromium \
  && apt update \
  && apt install -y chromium \
  && apt policy chromium | grep -q deb.debian.org \
  && apt clean \
  && rm -rf /var/lib/apt/lists/* \
  && for n in chrome chromium-browser google-chrome google-chrome-stable; do \
       ln -sf /usr/bin/chromium "/usr/local/bin/$n"; \
     done \
  && chromium --version

ENV CHROME_PATH=/usr/bin/chromium
ENV CHROME_BIN=/usr/bin/chromium
ENV PUPPETEER_EXECUTABLE_PATH=/usr/bin/chromium

ARG GO_VERSION=1.27.1
RUN set -ex \
  && ARCH="$(dpkg --print-architecture)" \
  && curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz" -o /tmp/go.tar.gz \
  && tar -C /usr/local -xzf /tmp/go.tar.gz \
  && rm /tmp/go.tar.gz

ENV PATH=/usr/local/go/bin:$PATH
ENV LANG=C.UTF-8
ENV TERM=xterm-256color

COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN set -ex \
  && chmod 0755 /usr/local/bin/bun \
  && ln -s /usr/local/bin/bun /usr/local/bin/bunx \
  && ln -s /usr/local/bin/bun /usr/local/bin/node \
  && bun --version

COPY bun-as-npm /usr/local/bin/npm
RUN set -e \
  && BUN_INSTALL=/usr/local bun install -g "@earendil-works/pi-coding-agent" \
  && chmod -R a+rX /usr/local/lib \
  && chmod 0755 /usr/local/bin/npm \
  && command -v pi

# Rootless podman behind the docker CLI and API; short names resolve to
# docker.io like they would under dockerd.
RUN set -ex \
  && touch /etc/containers/nodocker \
  && mkdir -p /etc/containers/registries.conf.d \
  && printf 'unqualified-search-registries = ["docker.io"]\nshort-name-mode = "permissive"\n' \
       > /etc/containers/registries.conf.d/10-docker-compat.conf \
  && mkdir -p /etc/environment.d \
  && printf 'DOCKER_HOST=unix://${XDG_RUNTIME_DIR}/podman/podman.sock\n' \
       > /etc/environment.d/20-docker-host.conf \
  && printf 'export DOCKER_HOST="unix://${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/podman/podman.sock"\n' \
       > /etc/profile.d/20-docker-host.sh \
  && chmod 0644 /etc/profile.d/20-docker-host.sh

RUN set -ex \
  && systemctl enable ssh \
  && systemctl enable systemd-resolved \
  && systemctl enable systemd-networkd \
  && systemctl enable systemd-udevd \
  && systemctl set-default multi-user.target \
  && systemctl mask -- \
    snapd.service \
    snapd.socket \
    snapd.seeded.service \
    snapd.snap-repair.timer \
    snapd.snap-repair.service \
    unattended-upgrades.service \
    apt-daily.timer \
    apt-daily-upgrade.timer \
    motd-news.service \
    motd-news.timer \
    update-notifier-download.timer \
    update-notifier-motd.timer \
    fwupd.service \
    fwupd-refresh.service \
    fwupd-refresh.timer \
    plymouth.service \
    plymouth-start.service \
    plymouth-quit.service \
    plymouth-quit-wait.service \
    plymouth-read-write.service \
    man-db.timer \
    dpkg-db-backup.timer \
    e2scrub_all.timer \
    e2scrub_reap.service \
    ubuntu-advantage.service \
    ua-reboot-cmds.service \
    apport.service \
    apport-autoreport.timer \
    ufw.service \
    systemd-networkd-wait-online.service \
    gnome-remote-desktop.service \
  && (id ubuntu || adduser --disabled-password --gecos "" ubuntu) \
  && echo 'ubuntu:ubuntu' | chpasswd \
  && adduser ubuntu sudo \
  && echo 'ubuntu ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/ubuntu \
  && chmod 0440 /etc/sudoers.d/ubuntu \
  && (grep -q '^ubuntu:' /etc/subuid || usermod --add-subuids 100000-165535 ubuntu) \
  && (grep -q '^ubuntu:' /etc/subgid || usermod --add-subgids 100000-165535 ubuntu) \
  && install -d -m 0755 /var/lib/systemd/linger \
  && touch /var/lib/systemd/linger/ubuntu

RUN set -ex \
  && printf 'LANG=C.UTF-8\nLC_ALL=C.UTF-8\n' > /etc/default/locale \
  && printf 'LANG=C.UTF-8\nLC_ALL=C.UTF-8\n' > /etc/locale.conf \
  && printf 'LANG=C.UTF-8\nLC_ALL=C.UTF-8\n' >> /etc/environment \
  && sed -i 's/^#\?AcceptEnv LANG LC_\*/#AcceptEnv LANG LC_*/' /etc/ssh/sshd_config

# ENV only reaches docker exec; booted as a VM, each of these is read by a
# different consumer (environment.d covers the user manager, so the desktop).
ARG VM_PATH_PREFIX=/usr/local/go/bin
RUN set -ex \
  && printf 'PATH=%s:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n' "$VM_PATH_PREFIX" >> /etc/environment \
  && printf 'PATH=%s:$PATH\nexport PATH\n' "$VM_PATH_PREFIX" > /etc/profile.d/10-vm-path.sh \
  && chmod 0644 /etc/profile.d/10-vm-path.sh \
  && printf 'PATH=%s:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n' "$VM_PATH_PREFIX" \
       > /etc/environment.d/10-vm-path.conf \
  && printf 'Defaults secure_path="%s:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"\n' "$VM_PATH_PREFIX" > /etc/sudoers.d/secure_path \
  && chmod 0440 /etc/sudoers.d/secure_path \
  && visudo -c \
  && mkdir -p /etc/systemd/system.conf.d \
  && printf '[Manager]\nDefaultEnvironment=PATH=%s:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n' "$VM_PATH_PREFIX" \
    > /etc/systemd/system.conf.d/10-vm-path.conf

# gnome-remote-desktop runs in user mode, headless, under the lingering ubuntu
# user's systemd: no login screen and no handover redirect, which the in-browser
# client cannot follow.
COPY virtual-sink.conf /etc/pipewire/pipewire.conf.d/virtual-sink.conf

RUN cat > /usr/local/bin/grd-setup.sh <<'EOF'
#!/bin/sh
set -eu

dir="$HOME/.local/share/gnome-remote-desktop"
mkdir -p "$dir"
if [ ! -f "$dir/tls.crt" ]; then
  openssl req -x509 -newkey rsa:4096 -nodes -days 3650 -subj "/CN=$(hostname)" \
    -keyout "$dir/tls.key" -out "$dir/tls.crt" 2>/dev/null
  chmod 0600 "$dir/tls.key"
fi

g="grdctl --headless"
$g rdp set-tls-cert "$dir/tls.crt"
$g rdp set-tls-key "$dir/tls.key"
$g rdp set-credentials ubuntu ubuntu
$g rdp disable-view-only
$g rdp set-port 3389
# dpipe always dials :3389, so a daemon that quietly moved to another port would
# just look like a dead guest.
$g rdp disable-port-negotiation
$g rdp enable
EOF

RUN chmod 0755 /usr/local/bin/grd-setup.sh

RUN cat > /etc/systemd/user/dummie-gnome-shell.service <<'EOF'
[Unit]
Description=Headless GNOME Shell
Requires=pipewire.service wireplumber.service
After=pipewire.service wireplumber.service

[Service]
Type=dbus
BusName=org.gnome.Mutter.RemoteDesktop
ExecStart=/usr/bin/gnome-shell --headless
Restart=on-failure
RestartSec=2

[Install]
WantedBy=default.target
EOF

RUN cat > /etc/systemd/user/dummie-remote-desktop.service <<'EOF'
[Unit]
Description=GNOME Remote Desktop (headless, user mode)
Requires=dummie-gnome-shell.service
After=dummie-gnome-shell.service
PartOf=dummie-gnome-shell.service

[Service]
ExecStartPre=/usr/local/bin/grd-setup.sh
ExecStart=/usr/libexec/gnome-remote-desktop-daemon --headless
Restart=on-failure
RestartSec=2

[Install]
WantedBy=default.target
EOF

RUN systemctl --global enable \
    pipewire.socket \
    pipewire-pulse.socket \
    wireplumber.service \
    podman.socket \
    dummie-gnome-shell.service \
    dummie-remote-desktop.service \
  && systemctl --global mask \
    gnome-keyring-daemon.socket \
    gnome-keyring-daemon.service

RUN mkdir -p /home/ubuntu/.pi/agent
COPY <<'EOF' /home/ubuntu/.pi/agent/APPEND_SYSTEM.md
- Never add comments unless asked.
- Network access is restricted. If you need a domain or IP whitelisted, ask the user with a reason in 10 words.
- For accessing a browser you can access chromium over CDP
EOF
COPY <<'EOF' /home/ubuntu/.pi/agent/skills/web-development/SKILL.md
---
name: web-development
description: "A base skill for developing web apps. Use this skill when you are starting with a fresh web development project for guidance on the architecture."
---
- golang echo server for backed (which serves APIs namespaced with /api/v1/ ) listening on port 8000 and host 0.0.0.0
- vuejs for frontend
- golang backend initializes the vuejs server on port 3000 and anything not coming on /api/v1/ gets internally routed to vuejs and served
EOF
COPY <<'EOF' /etc/bash_aliases
alias d=docker
alias dco="docker compose"
alias v=nvim
alias gst="git status"
alias gp="git push"
alias gl="git pull"
alias ga="git add"
alias gd="git diff"
alias gb="git branch"
EOF
COPY <<'EOF' /etc/tmux.conf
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
EOF
RUN set -ex \
  && chmod 0644 /etc/bash_aliases /etc/tmux.conf \
  && printf '\n[ -f /etc/bash_aliases ] && . /etc/bash_aliases\n' >> /etc/bash.bashrc

RUN chown -R ubuntu:ubuntu /home/ubuntu

USER ubuntu
WORKDIR /home/ubuntu
