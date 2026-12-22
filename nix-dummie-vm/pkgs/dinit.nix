{
  lib,
  buildGoModule,
  version,
}:
let
  root = ../../backstage/dinit;
in
buildGoModule {
  pname = "dinit";
  inherit version;

  src = lib.fileset.toSource {
    inherit root;
    fileset = lib.fileset.unions [
      (root + "/go.mod")
      (root + "/go.sum")
      (root + "/cmd")
      (root + "/internal")
    ];
  };

  vendorHash = "sha256-zplU+DXglOSiqWzNTpMyYhUZuEgBmCNZ18Ho+P+mtE0=";
  subPackages = [ "cmd/dinit" ];
  env.CGO_ENABLED = 0;
  ldflags = [
    "-s"
    "-w"
    "-X main.version=${version}"
  ];
  doCheck = false;

  meta.mainProgram = "dinit";
}
