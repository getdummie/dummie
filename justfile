GORELEASER := "docker.io/goreleaser/goreleaser:v2.17.1"
CONTROL_IMAGE := "docker.io/codingcoffee/dummie-control"
WEBSITE_IMAGE := "docker.io/codingcoffee/dummie-website"
IMAGE_PLATFORMS := "linux/amd64"
# podman defaults to OCI, which silently drops HEALTHCHECK; docker ignores this.
export BUILDAH_FORMAT := "docker"

# print the version everything is built from.
version:
  @cat VERSION

# cut a release: bump VERSION, commit, tag, publish the binaries to github, push
# the control image. bump is patch | minor | major. GITHUB_TOKEN must be set.
#
# VERSION is the source of truth. The tag is derived from it, and goreleaser is
# then pointed back at that tag -- so the file, the tag, the binaries and the
# image tag are one number by construction.
release bump:
  #!/usr/bin/env bash
  set -euo pipefail
  : "${GITHUB_TOKEN:?GITHUB_TOKEN is not set}"

  case "{{bump}}" in patch|minor|major) ;; *) echo "bump must be patch, minor or major" >&2; exit 1 ;; esac
  # --untracked-files=all explicitly: goreleaser runs in a container that has none
  # of your git config, so it counts untracked files as dirty whatever
  # status.showUntrackedFiles says here. Better to fail before the tag is pushed.
  [ -z "$(git status --porcelain --untracked-files=all)" ] || {
    echo "working tree is dirty (goreleaser counts untracked files too):" >&2
    git status --porcelain --untracked-files=all >&2
    exit 1
  }
  branch=$(git rev-parse --abbrev-ref HEAD)
  [ "$branch" = "main" ] || { echo "not on main (on $branch)" >&2; exit 1; }

  # Prove both images build before anything is published. They are the likeliest
  # step to fail -- lockfile drift, a tarball that will not extract, a base image
  # tag that moved -- and until this ran last, a failure there left the tag and
  # the github release already public with no images to go with them.
  #
  # Not free: it is a full build. But buildx caches the layers, so the pushing
  # builds at the end of this recipe mostly reuse this work rather than repeat it.
  echo "preflight: building images before tagging"
  just _preflight-images

  prev=$(tr -d '[:space:]' < VERSION)
  if git rev-parse -q --verify "refs/tags/v${prev}" >/dev/null; then
    IFS=. read -r major minor patch <<< "$prev"
    case "{{bump}}" in
      major) major=$((major + 1)); minor=0; patch=0 ;;
      minor) minor=$((minor + 1)); patch=0 ;;
      patch) patch=$((patch + 1)) ;;
    esac
    next="${major}.${minor}.${patch}"
    echo "releasing ${prev} -> ${next}"
  else
    # The version in the file has never shipped, so it is what ships -- ignoring
    # the requested bump. This is how the first release comes out as 0.0.1 rather
    # than as a bump of it.
    next="$prev"
    echo "v${next} is not tagged yet; releasing it as-is (ignoring {{bump}})"
  fi
  tag="v${next}"

  if [ "$next" != "$prev" ]; then
    echo "$next" > VERSION
    # dext keeps its own copy so the source zip AMO rebuilds is self-contained.
    sed -i -E 's/^(  "version": )"[^"]*"/\1"'"$next"'"/' dext/package.json
    git add VERSION dext/package.json
    git commit -m "chore: release ${tag}"
  fi
  git tag -a "$tag" -m "$tag"
  git push origin main "$tag"

  just _goreleaser release --clean
  just release-image "$next"
  just release-website-image "$next"

# build the store zips for the chrome web store and AMO, in a container, into
# dext/.output/release: the extension, plus the sources zip AMO needs to review.
release-extension:
  #!/usr/bin/env bash
  set -euo pipefail
  v=$(tr -d '[:space:]' < VERSION)
  grep -q "\"version\": \"${v}\"" dext/package.json || { echo "dext/package.json is not at ${v}" >&2; exit 1; }
  out=dext/.output/release
  rm -rf "$out"
  docker buildx build -f dext/Containerfile.release --output "type=local,dest=${out}" dext/
  ls -1 "$out"

# build both images without tagging or pushing, to prove they build. Used as the
# release preflight; VERSION is a placeholder because nothing here is published.
_preflight-images:
  #!/usr/bin/env bash
  set -euo pipefail
  docker buildx build \
    --platform "{{IMAGE_PLATFORMS}}" \
    -f control/Dockerfile \
    --build-arg VERSION="preflight" \
    --build-arg COMMIT="$(git rev-parse --short HEAD)" \
    --build-arg DATE="$(git log -1 --format=%cI)" \
    -t "{{CONTROL_IMAGE}}:preflight" \
    control/
  docker buildx build \
    --platform "{{IMAGE_PLATFORMS}}" \
    -f website/Dockerfile \
    -t "{{WEBSITE_IMAGE}}:preflight" \
    website/

# build the binaries and the image without tagging, pushing or publishing anything.
release-snapshot:
  #!/usr/bin/env bash
  set -euo pipefail
  just _goreleaser release --clean --snapshot --skip=publish
  docker buildx build \
    --platform "{{IMAGE_PLATFORMS}}" \
    -f control/Dockerfile \
    --build-arg VERSION="$(tr -d '[:space:]' < VERSION)-snapshot" \
    --build-arg COMMIT="$(git rev-parse --short HEAD)" \
    --build-arg DATE="$(git log -1 --format=%cI)" \
    -t "{{CONTROL_IMAGE}}:snapshot" \
    control/
  docker buildx build \
    --platform "{{IMAGE_PLATFORMS}}" \
    -f website/Dockerfile \
    -t "{{WEBSITE_IMAGE}}:snapshot" \
    website/

# build and push the control image for a version that is already tagged. Takes
# the bare number (0.0.3), the way VERSION and the release notes write it; the
# git tag it reads the commit and date from is v-prefixed.
release-image version:
  #!/usr/bin/env bash
  set -euo pipefail
  docker buildx build \
    --platform "{{IMAGE_PLATFORMS}}" \
    -f control/Dockerfile \
    --build-arg VERSION="{{version}}" \
    --build-arg COMMIT="$(git rev-list -n1 --abbrev-commit "v{{version}}")" \
    --build-arg DATE="$(git log -1 --format=%cI "v{{version}}")" \
    -t "{{CONTROL_IMAGE}}:{{version}}" \
    -t "{{CONTROL_IMAGE}}:latest" \
    control/
  docker push "{{CONTROL_IMAGE}}:{{version}}"
  docker push "{{CONTROL_IMAGE}}:latest"

# build and push the website image for a version that is already tagged. Takes
# the bare number, like release-image. The site carries no build-time reference
# to any control plane -- CONSOLE_URL is read at container start -- so there is
# nothing version-shaped to stamp into it beyond the tag.
release-website-image version:
  #!/usr/bin/env bash
  set -euo pipefail
  docker buildx build \
    --platform "{{IMAGE_PLATFORMS}}" \
    -f website/Dockerfile \
    -t "{{WEBSITE_IMAGE}}:{{version}}" \
    -t "{{WEBSITE_IMAGE}}:latest" \
    website/
  docker push "{{WEBSITE_IMAGE}}:{{version}}"
  docker push "{{WEBSITE_IMAGE}}:latest"

# goreleaser in a container, so the binaries never depend on the host toolchain.
# GOTOOLCHAIN=auto lets it fetch the Go the go.mod files ask for.
_goreleaser *args:
  #!/usr/bin/env bash
  set -euo pipefail
  docker run --rm \
    -v "$PWD:/src" -w /src \
    -v "${HOME}/go/pkg/mod:/go/pkg/mod" \
    -e GITHUB_TOKEN -e GOTOOLCHAIN=auto \
    --entrypoint sh "{{GORELEASER}}" -c \
    'git config --global --add safe.directory /src && exec goreleaser "$@"' -- {{args}}

vm-start:
  #!/usr/bin/env bash
  cd nix-vms/
  nix run

vm-stop:
  #!/usr/bin/env bash
  cd nix-vms/
  nix run ".#qemu-host-1" -- stop

vm-clean:
  #!/usr/bin/env bash
  set -euo pipefail
  cd nix-vms/
  nix run ".#qemu-host-1" -- stop
  rm -rf .microqemu/qemu-host-1/console.log .microqemu/qemu-host-1/rootfs.ext4
  ssh-keygen -R 10.68.0.2

vm-stats:
  #!/usr/bin/env bash
  set -euo pipefail
  cd nix-vms/
  nix run ".#qemu-host-1" -- stats

vm-ssh-1:
  #!/usr/bin/env bash
  set -euo pipefail
  cd nix-vms/
  # ephemeral VM: host key changes every boot, so skip known_hosts entirely
  # (no prompt, no "IDENTIFICATION HAS CHANGED" on rebuild).
  ssh -o StrictHostKeyChecking=no \
      -o UserKnownHostsFile=/dev/null \
      -o LogLevel=ERROR \
      -p 2222 \
      ubuntu@10.68.0.2

vm-ssh-2:
  #!/usr/bin/env bash
  set -euo pipefail
  cd nix-vms/
  # ephemeral VM: host key changes every boot, so skip known_hosts entirely
  # (no prompt, no "IDENTIFICATION HAS CHANGED" on rebuild).
  ssh -o StrictHostKeyChecking=no \
      -o UserKnownHostsFile=/dev/null \
      -o LogLevel=ERROR \
      -p 2222 \
      ubuntu@10.68.0.3

# attach to the VM's serial console via QEMU (no ssh/network needed). Ctrl-] to detach.
vm-console:
  #!/usr/bin/env bash
  set -euo pipefail
  cd nix-vms/
  nix run ".#qemu-host-1" -- console

image-build target:
  #!/usr/bin/env bash
  set -euo pipefail
  cd images/{{target}}/
  docker build -t {{target}} .
  cid=$(docker create {{target}})
  rm -f rootfs.tar
  docker export "$cid" -o rootfs.tar
  docker rm "$cid"

# Find kernel versions here: https://git.kernel.org/pub/scm/linux/kernel/git/stable/linux.git

kernel-setup variant version:
  #!/usr/bin/env bash
  case "{{ variant }}" in
    host|guest) ;;
    *) echo "error: variant must be 'host' or 'guest', got '{{ variant }}'" >&2; exit 1 ;;
  esac
  cd kernel
  git clone --depth 1 --branch "{{version}}" https://git.kernel.org/pub/scm/linux/kernel/git/stable/linux.git "linux-{{variant}}-{{version}}"

kernel-build variant version:
  #!/usr/bin/env bash
  case "{{ variant }}" in
    host|guest) ;;
    *) echo "error: variant must be 'host' or 'guest', got '{{ variant }}'" >&2; exit 1 ;;
  esac
  cd kernel
  nix-shell --run '
    set -euo pipefail
    cd "linux-{{variant}}-{{version}}"
    make kernelversion
    make defconfig
    ../{{variant}}/optimize.sh
    make olddefconfig
    make -j"$(nproc)" bzImage
  '

# regenerate the python sdk from the control api spec. The recipe lives in
# control/justfile so it also runs inside the sdk container, where /app is control/.
sdk-python:
  #!/usr/bin/env bash
  set -euo pipefail
  cd control/
  just sdk-python

# capture README screenshots, light and dark split on a diagonal, into docs/screenshots.
# needs the console on localhost:1323 and DUMMIE_EMAIL / DUMMIE_PASSWORD in the env.
generate-screenshots *args:
  #!/usr/bin/env bash
  set -euo pipefail
  docker build -f scripts/screenshots.Dockerfile -t dummie-screenshots scripts
  mkdir -p docs/screenshots
  docker run --rm --network host --user "$(id -u):$(id -g)" \
    -v "$PWD/docs/screenshots:/out" \
    -e DUMMIE_EMAIL -e DUMMIE_PASSWORD \
    dummie-screenshots {{args}}
