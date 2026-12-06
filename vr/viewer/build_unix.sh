#!/bin/bash
# Builds syndwars-hd (the desktop game, either look) and swars-music on
# Linux and macOS, into build/vr-viewer. (Windows: build.sh, which also
# builds the VR programs.)
#
# Needs: the game's libraries (tools/decomp-agent/build.sh --x64, into
# build/x64, or $SWARS_GAME_BUILD), and the libraries the game was
# configured with (SDL2, OpenAL, vorbisfile, libpng, WildMidi), libvorbisenc,
# OpenGL and the GLM headers ($GLM_INCLUDE if not in the system's).
#
# Linux: the libraries that aren't the system's are copied into
# build/vr-viewer/lib (the programs look there first: rpath $ORIGIN/lib);
# libstdc++ is linked in.
# macOS: build/vr-viewer/SyndicateWars.app, with its libraries
# (dylibbundler) and ad-hoc signed.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/../.." && pwd)"
GAME="${SWARS_GAME_BUILD:-$REPO/build/x64}"
OUT="$REPO/build/vr-viewer"
OS="$(uname -s)"
CXX="${CXX:-g++}"
CC="${CC:-gcc}"
for lib in src/libswarscore.a src/libswarsview.a src/libswarsfe.a src/libswarstest.a \
        lib/libswworld.a lib/libswrender.a lib/libbullfrog.a lib/libbfsound.a; do
    if [ ! -f "$GAME/$lib" ]; then
        echo "missing $GAME/$lib: run tools/decomp-agent/build.sh --x64 first"
        exit 1
    fi
done
mkdir -p "$OUT"
VERSION="${SWARS_VERSION:-$(git -C "$REPO" describe --tags --always --dirty 2>/dev/null || echo dev)}"

# the libraries the game was linked with (its configure found them)
# (their -l, the system's -L folders and macOS's frameworks; not the game's
# own libraries, linked whole below)
GAME_LIBS=$(sed -n 's/^LIBS = //p' "$GAME/src/Makefile" | awk '{
    for (i = 1; i <= NF; i++) {
        t = $i
        if (t == "-framework" && i < NF) { printf "%s %s ", t, $(i + 1); i++; continue }
        if (t ~ /^-l/ && t !~ /^-l(bullfrog|bfsound|swworld|swrender)$/) printf "%s ", t
        else if (t ~ /^-L/ && t !~ /top_builddir/) printf "%s ", t
        else if (t ~ /^-Wl,/) printf "%s ", t
    } }')
GAME_LDFLAGS=$(sed -n 's/^LDFLAGS = //p' "$GAME/src/Makefile")
SDL_INC="$(pkg-config --variable=includedir sdl2)"
INC="-I$REPO/src -I$SDL_INC"
[ -n "${GLM_INCLUDE:-}" ] && INC="$INC -I$GLM_INCLUDE"
CXXFLAGS="-std=c++17 -O2 -g -Wall -Wno-unused-function -DSWARS_VERSION=\"$VERSION\" -DVR_DESKTOP_GAME=1 $INC"

if [ "$OS" = Darwin ]; then
    WHOLE=""
    for l in "$GAME/src/libswarscore.a" "$GAME/src/libswarsfe.a" "$GAME/src/libswarstest.a" "$GAME/src/libswarsview.a"; do
        WHOLE="$WHOLE -Wl,-force_load,$l"
    done
    GROUP="$GAME/lib/libswrender.a $GAME/lib/libswworld.a $GAME/lib/libbullfrog.a $GAME/lib/libbfsound.a"
    # the game's packed tables hold unaligned pointers (see configure.ac)
    GL="-framework OpenGL -Wl,-no_fixup_chains"
    RPATH=""
    STATIC_CXX=""
else
    WHOLE="-Wl,--whole-archive $GAME/src/libswarscore.a $GAME/src/libswarsfe.a $GAME/src/libswarstest.a $GAME/src/libswarsview.a -Wl,--no-whole-archive"
    GROUP="-Wl,--start-group $GAME/lib/libswrender.a $GAME/lib/libswworld.a $GAME/lib/libbullfrog.a $GAME/lib/libbfsound.a -Wl,--end-group"
    GL="-lGL -ldl"
    RPATH="-Wl,-rpath,\$ORIGIN/lib"
    STATIC_CXX="-static-libstdc++ -static-libgcc"
fi

# the single-header libraries, compiled once
if [ ! -f "$OUT/third_party.o" ] || [ "$HERE/third_party.cpp" -nt "$OUT/third_party.o" ]; then
    $CXX -std=c++17 -O2 -c -o "$OUT/third_party.o" "$HERE/third_party.cpp"
fi
# shellcheck disable=SC2086
$CXX $CXXFLAGS -o "$OUT/syndwars-hd" "$HERE/hd_main.cpp" "$OUT/third_party.o" \
    $WHOLE $GROUP $GAME_LDFLAGS $GAME_LIBS $GL -lpthread -lm $RPATH $STATIC_CXX
# shellcheck disable=SC2086
$CC -O2 -Wall -Wno-format-truncation -o "$OUT/swars-music" "$REPO/util/swars-music.c" \
    $(pkg-config --cflags --libs vorbisenc vorbis ogg) -lm $RPATH
mkdir -p "$OUT/fonts"
cp "$HERE/fonts/ShareTechMono-Regular.ttf" "$HERE/fonts/OFL.txt" "$OUT/fonts/"

if [ "$OS" = Darwin ]; then
    APP="$OUT/SyndicateWars.app"
    rm -rf "$APP"
    mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" "$APP/Contents/Frameworks"
    cp "$OUT/syndwars-hd" "$OUT/swars-music" "$APP/Contents/MacOS/"
    cp -R "$OUT/fonts" "$APP/Contents/Resources/"
    cat >"$APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Syndicate Wars</string>
  <key>CFBundleIdentifier</key><string>io.github.spd13.syndicate-vr.game</string>
  <key>CFBundleExecutable</key><string>syndwars-hd</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>${VERSION}</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
EOF
    dylibbundler -od -b -cd -x "$APP/Contents/MacOS/syndwars-hd" -x "$APP/Contents/MacOS/swars-music" \
        -d "$APP/Contents/Frameworks" -p @executable_path/../Frameworks/
    codesign --force --deep --sign - "$APP"
    echo "BUILD OK: $APP ($VERSION)"
else
    # the libraries a player's system may lack, or have in other versions
    rm -rf "$OUT/lib"
    mkdir -p "$OUT/lib"
    for f in "$OUT/syndwars-hd" "$OUT/swars-music"; do
        ldd "$f" | awk '/=> \// {print $3}' |
            grep -E '/lib(SDL2|openal|vorbis|vorbisfile|vorbisenc|ogg|png16|WildMidi|sndio|FLAC|opus)[-.]' || true
    done | sort -u | while read -r so; do
        cp -L "$so" "$OUT/lib/"
    done
    echo "BUILD OK: $OUT/syndwars-hd, $OUT/swars-music ($VERSION); bundled: $(ls "$OUT/lib" | tr '\n' ' ')"
fi
