{
  description = "NixOS guests for dummie: the platform module and the base config";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      lib = nixpkgs.lib;
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = f: lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
      version = lib.removeSuffix "\n" (builtins.readFile ../VERSION);

      nixpkgsLock = lib.optionalAttrs (nixpkgs ? rev) {
        inherit (nixpkgs) rev narHash lastModified;
      };

      base =
        system:
        lib.nixosSystem {
          inherit system;
          modules = [
            self.nixosModules.default
            ./template/configuration.nix
          ];
        };
    in
    {
      overlays.default = import ./overlays { inherit version; };

      nixosModules.default = import ./module { inherit version nixpkgsLock; };

      nixosConfigurations = {
        dummie = base "x86_64-linux";
        dummie-aarch64 = base "aarch64-linux";
      };

      packages = forAllSystems (
        pkgs:
        let
          p = self.overlays.default pkgs pkgs;
        in
        {
          inherit (p) dinit go-pinned bun-shims;
        }
      );

      images = {
        x86_64-linux = self.nixosConfigurations.dummie.config.system.build.dummieImage;
        aarch64-linux = self.nixosConfigurations.dummie-aarch64.config.system.build.dummieImage;
      };
    };
}
