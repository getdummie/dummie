{ version }:
final: prev:
let
  goVersion = "1.27.1";
  goArch = {
    x86_64-linux = {
      arch = "amd64";
      hash = "sha256-Y9M58NpatTY1pW8kkKeYTf4S38/yKtdJ9j7a9ZAWhEU=";
    };
    aarch64-linux = {
      arch = "arm64";
      hash = "sha256-NFC0Wj+e6FaHknNqXF5wofLps2w1qPdJWMA+UdfZK+w=";
    };
  };
  goSrc = goArch.${final.stdenv.hostPlatform.system};
in
{
  dinit = final.callPackage ../pkgs/dinit.nix { inherit version; };

  # A separate attribute, not an override of `go`: replacing `go` would rebuild
  # every Go package in nixpkgs from source instead of using the binary cache.
  go-pinned = final.stdenvNoCC.mkDerivation {
    pname = "go";
    version = goVersion;
    src = final.fetchurl {
      url = "https://go.dev/dl/go${goVersion}.linux-${goSrc.arch}.tar.gz";
      inherit (goSrc) hash;
    };
    dontStrip = true;
    dontPatchELF = true;
    dontCheckForBrokenSymlinks = true;
    installPhase = ''
      mkdir -p $out/share/go $out/bin
      cp -r . $out/share/go
      ln -s $out/share/go/bin/go $out/share/go/bin/gofmt $out/bin/
    '';
  };

  bun-shims = final.runCommand "bun-shims" { } ''
    install -Dm755 ${../../images/dubuntu-desktop/bun-as-npm} $out/bin/npm
    ln -s ${final.bun}/bin/bun $out/bin/node
  '';
}
