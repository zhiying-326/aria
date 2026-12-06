{
  description = "Aria — a local music player built with MyGo";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};

      # MyGo loads everything with purego.Dlopen by soname (no cgo, no
      # pkg-config), so on NixOS the libraries must be on LD_LIBRARY_PATH.
      # Aria uses the native ui (GTK3 + OpenGL), not a webview, so
      # webkitgtk/gstreamer are not needed. glibc is included because a
      # pure-Go binary has no libc loaded for Dlopen("libc.so.6") to find.
      runtimeLibs = with pkgs; [
        glibc
        gtk3
        glib
        gdk-pixbuf
        cairo
        pango
        atk
        libepoxy
        libglvnd
        libpulseaudio
        alsa-lib
        ffmpeg.lib
        wayland
        libx11
        libxtst
      ];
      libPath = pkgs.lib.makeLibraryPath runtimeLibs;

      # GTK also needs its data: the GSettings schemas (the file chooser
      # aborts without org.gtk.Settings.FileChooser), the icon themes and
      # the mime database. On NixOS these live in the store, found through
      # XDG_DATA_DIRS rather than /usr/share.
      schemaDirs = map (p: "${p}/share/gsettings-schemas/${p.name}") [
        pkgs.gtk3
        pkgs.gsettings-desktop-schemas
      ];
      dataDirs = pkgs.lib.concatStringsSep ":" (schemaDirs ++ [
        "${pkgs.hicolor-icon-theme}/share"
        "${pkgs.adwaita-icon-theme}/share"
        "${pkgs.shared-mime-info}/share"
      ]);

      # build-windows: cross-compile the Windows GUI binary from Linux.
      # MyGo is pure Go (purego + x/sys), so no mingw or cgo is needed.
      build-windows = pkgs.writeShellScriptBin "build-windows" ''
        set -euo pipefail
        mkdir -p build
        GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
          go build -trimpath -ldflags "-s -w -H windowsgui" -o build/aria.exe .
        echo "built build/aria.exe"
      '';

      # build-linux: native debug build into build/ (run it inside the
      # dev shell so LD_LIBRARY_PATH is set).
      build-linux = pkgs.writeShellScriptBin "build-linux" ''
        set -euo pipefail
        mkdir -p build
        CGO_ENABLED=0 go build -o build/aria .
        echo "built build/aria"
      '';
      # test-race: the race detector needs cgo, which the shell otherwise
      # keeps off for pure-Go cross-builds.
      test-race = pkgs.writeShellScriptBin "test-race" ''
        CGO_ENABLED=1 go test -race ./...
      '';
    in
    {
      devShells.${system}.default = pkgs.mkShell {
        packages = with pkgs; [
          go # matches go.mod (1.27.4 in current unstable)
          gopls
          gotools
          delve
          build-windows
          build-linux
          test-race
        ];

        # Keep builds pure-Go so cross-compilation never breaks by accident.
        CGO_ENABLED = "0";

        # GtkFileChooserNative (what MyGo's dialogs use) goes through the
        # xdg-desktop-portal FileChooser — dux-files on this desktop — when
        # asked, and falls back to the plain GTK dialog where no portal
        # answers.
        GTK_USE_PORTAL = "1";

        # For `go run .` / `go test` / delve inside the shell.
        LD_LIBRARY_PATH = libPath;

        # GTK's data too, prepended so the session's own directories stay
        # reachable.
        shellHook = ''
          export XDG_DATA_DIRS="${dataDirs}''${XDG_DATA_DIRS:+:$XDG_DATA_DIRS}"
        '';
      };

      # Native Linux (NixOS) package: nix build .#aria
      packages.${system} = {
        aria = pkgs.buildGoModule {
          pname = "aria";
          version = "0.1.0";
          src = self;
          vendorHash = "sha256-4EncgJKT+Fhz+ALoB+BKkM7A+H/aljtWVEKepPQjOdQ=";
          subPackages = [ "." ];
          env.CGO_ENABLED = 0;
          ldflags = [ "-s" "-w" ];
          doCheck = false; # tests run in the dev shell instead

          nativeBuildInputs = [ pkgs.makeWrapper ];
          postInstall = ''
            wrapProgram $out/bin/aria \
              --prefix LD_LIBRARY_PATH : ${libPath} \
              --prefix XDG_DATA_DIRS : ${dataDirs} \
              --set GTK_USE_PORTAL 1
          '';
        };
        default = self.packages.${system}.aria;
      };
    };
}
