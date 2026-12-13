{
  description = "beanstack development environment";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    git-hooks = {
      url = "github:cachix/git-hooks.nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    { nixpkgs, git-hooks, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forEachSystem = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});

      tools = pkgs: [
        pkgs.actionlint
        pkgs.go_1_27
        pkgs.golangci-lint
        pkgs.just
        pkgs.stdenv.cc
      ];

      cgo = pkgs: {
        CGO_CFLAGS = "-I${pkgs.ceph.dev}/include";
        CGO_LDFLAGS = "-L${pkgs.ceph.lib}/lib";
      };

      cgoExports =
        pkgs:
        pkgs.lib.concatStrings (
          pkgs.lib.mapAttrsToList (name: value: "export ${name}=${pkgs.lib.escapeShellArg value}\n") (
            cgo pkgs
          )
        );

      grant =
        pkgs:
        let
          releases = {
            x86_64-linux = {
              platform = "linux_amd64";
              hash = "sha256-4CEj6pKGYR0Bul/y1xujQieZFAKsWqZo3B0fQFc4Jfc=";
            };
            aarch64-linux = {
              platform = "linux_arm64";
              hash = "sha256-zAhggkGNN1y3gU5RChj+1f5ZIWQnMJlZXGZyvKiVff0=";
            };
          };
          release = releases.${pkgs.stdenv.hostPlatform.system};
        in
        pkgs.stdenvNoCC.mkDerivation (finalAttrs: {
          pname = "grant";
          version = "0.7.1";
          src = pkgs.fetchurl {
            url = "https://github.com/anchore/grant/releases/download/v${finalAttrs.version}/grant_${finalAttrs.version}_${release.platform}.tar.gz";
            inherit (release) hash;
          };
          sourceRoot = ".";
          installPhase = ''
            install -D -m 755 grant $out/bin/grant
          '';
        });

      hooks =
        pkgs:
        git-hooks.lib.${pkgs.stdenv.hostPlatform.system}.run {
          src = ./.;
          hooks = {
            just-test = {
              enable = true;
              name = "just test";
              entry = toString (
                pkgs.writeShellScript "just-test" ''
                  export PATH=${pkgs.lib.makeBinPath (tools pkgs)}:$PATH
                  ${cgoExports pkgs}
                  just test
                ''
              );
              pass_filenames = false;
            };
            lint = {
              enable = true;
              name = "just lint";
              entry = toString (
                pkgs.writeShellScript "just-lint" ''
                  export PATH=${pkgs.lib.makeBinPath (tools pkgs)}:$PATH
                  ${cgoExports pkgs}
                  just lint
                ''
              );
              pass_filenames = false;
            };
            terraform-lint = {
              enable = true;
              name = "just terraform::lint";
              entry = toString (
                pkgs.writeShellScript "just-terraform-lint" ''
                  export PATH=${pkgs.lib.makeBinPath (tools pkgs)}:$PATH
                  just terraform::lint
                ''
              );
              pass_filenames = false;
            };
            arch = {
              enable = true;
              name = "just arch";
              entry = toString (
                pkgs.writeShellScript "just-arch" ''
                  export PATH=${pkgs.lib.makeBinPath (tools pkgs)}:$PATH
                  just arch
                ''
              );
              pass_filenames = false;
            };
            reuse = {
              enable = true;
              name = "reuse lint";
              entry = "${pkgs.reuse}/bin/reuse lint";
              pass_filenames = false;
            };
            secrets = {
              enable = true;
              name = "gitleaks";
              entry = "${pkgs.gitleaks}/bin/gitleaks git --pre-commit --staged --redact --no-banner";
              pass_filenames = false;
            };
          };
        };
    in
    {
      devShells = forEachSystem (pkgs: {
        default = pkgs.mkShell {
          packages = tools pkgs ++ [
            pkgs.bats
            pkgs.buf
            pkgs.bpftools
            pkgs.curl
            pkgs.gitleaks
            pkgs.govulncheck
            pkgs.hurl
            (grant pkgs)
            pkgs.jq
            pkgs.nats-server
            pkgs.opentofu
            pkgs.parallel
            pkgs.protoc-gen-connect-go
            pkgs.protoc-gen-go
            pkgs.reuse
            pkgs.rqlite
            pkgs.syft
          ];
          env = cgo pkgs;
          shellHook = (hooks pkgs).shellHook;
        };
      });

      formatter = forEachSystem (pkgs: pkgs.nixfmt);
    };
}
