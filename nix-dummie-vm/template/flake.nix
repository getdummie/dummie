{
  description = "This VM's NixOS configuration";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    dummie.url = "github:getdummie/dummie/v@version@?dir=nix-dummie-vm";
    dummie.inputs.nixpkgs.follows = "nixpkgs";
  };

  outputs =
    { nixpkgs, dummie, ... }:
    {
      nixosConfigurations.dummie = nixpkgs.lib.nixosSystem {
        system = "@system@";
        modules = [
          dummie.nixosModules.default
          ./configuration.nix
        ];
      };
    };
}
