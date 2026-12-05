#!/bin/bash
# Builds the launcher into build/launcher:
#   launcher/build.sh [VERSION]      (default $SWARS_VERSION, else dev)
# Windows (MSYS2/Git Bash, MinGW gcc for cgo): syndicate-vr-launcher.exe,
# a windowed program. Linux: syndicate-vr-launcher (needs the X11/GL
# headers: libgl1-mesa-dev xorg-dev). macOS: "Syndicate Wars.app",
# arm64 + x86_64 in one, ad-hoc signed.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/.." && pwd)"
OUT="$REPO/build/launcher"
VERSION="${1:-${SWARS_VERSION:-dev}}"
mkdir -p "$OUT"
cd "$HERE"
export CGO_ENABLED=1
LDFLAGS="-s -w -X main.Version=$VERSION"
case "$(uname -s)" in
MINGW* | MSYS* | CYGWIN*)
    if ! command -v gcc >/dev/null && [ -d /c/msys64/mingw64/bin ]; then
        export PATH="/c/msys64/mingw64/bin:$PATH"
    fi
    # the program's icon (assets/icon.ico), through a resource object Go links
    if command -v windres >/dev/null; then
        echo '1 ICON "assets/icon.ico"' >"$OUT/icon.rc"
        windres -O coff -I . -o rsrc_windows_amd64.syso "$OUT/icon.rc"
    fi
    go build -trimpath -ldflags "$LDFLAGS -H windowsgui" -o "$OUT/syndicate-vr-launcher.exe" .
    rm -f rsrc_windows_amd64.syso
    echo "BUILD OK: $OUT/syndicate-vr-launcher.exe ($VERSION)"
    ;;
Darwin)
    APP="$OUT/Syndicate Wars.app"
    rm -rf "$APP"
    mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
    for arch in arm64 amd64; do
        carch=$([ "$arch" = amd64 ] && echo x86_64 || echo arm64)
        GOARCH=$arch CC="clang -arch $carch" CGO_CFLAGS="-mmacosx-version-min=11.0" \
            CGO_LDFLAGS="-mmacosx-version-min=11.0" \
            go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/launcher-$arch" .
    done
    # the icon: assets/icon.png in the sizes macOS wants
    ICONSET="$OUT/icon.iconset"
    rm -rf "$ICONSET" && mkdir -p "$ICONSET"
    for s in 16 32 128 256 512; do
        sips -z $s $s assets/icon.png --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
        d=$((s * 2))
        if [ $d -le 512 ]; then
            sips -z $d $d assets/icon.png --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
        fi
    done
    iconutil -c icns -o "$APP/Contents/Resources/icon.icns" "$ICONSET"
    rm -rf "$ICONSET"
    lipo -create -output "$APP/Contents/MacOS/syndicate-vr-launcher" "$OUT/launcher-arm64" "$OUT/launcher-amd64"
    rm -f "$OUT/launcher-arm64" "$OUT/launcher-amd64"
    cat >"$APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Syndicate Wars</string>
  <key>CFBundleDisplayName</key><string>Syndicate Wars</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundleIdentifier</key><string>io.github.spd13.syndicate-vr</string>
  <key>CFBundleExecutable</key><string>syndicate-vr-launcher</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>${VERSION}</string>
  <key>CFBundleVersion</key><string>${VERSION}</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
EOF
    codesign --force --deep --sign - "$APP"
    echo "BUILD OK: $APP ($VERSION)"
    ;;
*)
    go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/syndicate-vr-launcher" .
    echo "BUILD OK: $OUT/syndicate-vr-launcher ($VERSION)"
    ;;
esac
