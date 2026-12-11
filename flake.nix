{
  description = "Axiom CLI";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";

  outputs =
    { self, nixpkgs }:
    {
      packages =
        nixpkgs.lib.genAttrs
          [
            "aarch64-darwin"
            "aarch64-linux"
            "x86_64-linux"
          ]
          (
            system:
            let
              pkgs = nixpkgs.legacyPackages.${system};
              # The release workflow verifies that the plugin and CLI versions match.
              version = (builtins.fromJSON (builtins.readFile ./.claude-plugin/plugin.json)).version;
              axiom = pkgs.buildGoModule {
                pname = "axiom";
                inherit version;
                src = self;
                goSum = ./go.sum;
                vendorHash = "sha256-TTLM37rBllqqhNyVQoYhN/6AEEHs88jp8JWUMByshlk=";
                subPackages = [ "cmd/axiom" ];

                env.CGO_ENABLED = 0;
                tags = [
                  "osusergo"
                  "netgo"
                  "static_build"
                ];
                ldflags = [
                  "-s"
                  "-w"
                  "-X github.com/axiomhq/pkg/version.release=${version}"
                ];

                meta = {
                  description = "Axiom command-line interface";
                  homepage = "https://github.com/axiomhq/cli";
                  license = pkgs.lib.licenses.mit;
                  mainProgram = "axiom";
                };
              };
            in
            {
              inherit axiom;
              default = axiom;
            }
          );
    };
}
