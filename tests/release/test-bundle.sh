#!/usr/bin/env bash
#
# test-bundle.sh — Check a release ffmpeg bundle on the platform it is for.
#
# Usage: bash tests/release/test-bundle.sh <target> <dir with ffmpeg and ffprobe>
#
# Checks that the binaries have the current fio layer, don't need newer or
# other system libraries than before, and still have the encoders each platform
# is supposed to have, then runs real encoders through a server and client.
# On Windows, run it with Git Bash.
#
set -euo pipefail

TARGET="$1"
BIN="$(cd "$2" && pwd)"
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
EXE=""
[[ "$TARGET" == win64 ]] && EXE=".exe"

fail() { echo "FAIL: $*"; exit 1; }
pass() { echo "PASS: $*"; }

echo "=== test-bundle: $TARGET ==="

# --- Binaries ---
"$BIN/ffmpeg$EXE" -hide_banner -version | head -1
"$BIN/ffprobe$EXE" -hide_banner -version | head -1
for b in ffmpeg ffprobe; do
    grep -qa FFOIP_TOKEN "$BIN/$b$EXE" || fail "$b has no current fio layer"

    case "$TARGET" in
        linux*)
            GLIBC=$(grep -aoE 'GLIBC_2\.[0-9]+' "$BIN/$b" | sort -uV | tail -1)
            [ "$(printf '%s\n' "$GLIBC" GLIBC_2.28 | sort -V | tail -1)" = GLIBC_2.28 ] ||
                fail "$b needs $GLIBC, newer than GLIBC_2.28"
            ;;
        mac*)
            LIBS=$(otool -L "$BIN/$b" | tail -n +2 | grep -vE '^\s+(/usr/lib/|/System/Library/)' || true)
            [ -z "$LIBS" ] || fail "$b links libraries that aren't part of macOS: $LIBS"
            MINOS=$(otool -l "$BIN/$b" | awk '/LC_BUILD_VERSION/{f=1} f && /minos/{print $2; exit}')
            [ "$MINOS" = 12.0 ] || fail "$b needs macOS $MINOS, expected 12.0"
            ;;
    esac
done
pass "fio layer present, system requirements unchanged"

# --- Features ---
ENCODERS="libx264 libx265 libsvtav1 libvpx-vp9 libopus libmp3lame libwebp"
case "$TARGET" in
    linux64)    ENCODERS+=" h264_nvenc hevc_nvenc av1_nvenc h264_qsv av1_qsv h264_vaapi av1_vaapi h264_amf av1_vulkan libfdk_aac" ;;
    linuxarm64) ENCODERS+=" h264_nvenc hevc_nvenc h264_rkmpp hevc_rkmpp h264_vaapi libfdk_aac" ;;
    win64)      ENCODERS+=" h264_nvenc hevc_nvenc av1_nvenc h264_qsv av1_qsv h264_amf av1_amf h264_mf libfdk_aac" ;;
    mac*)       ENCODERS+=" h264_videotoolbox hevc_videotoolbox aac_at" ;;
    *)          fail "unknown target $TARGET" ;;
esac
HAVE=$("$BIN/ffmpeg$EXE" -hide_banner -encoders | awk '{print $2}')
for e in $ENCODERS; do
    grep -qx "$e" <<< "$HAVE" || fail "encoder $e is missing"
done
FILTERS=$("$BIN/ffmpeg$EXE" -hide_banner -filters | awk '{print $2}')
for f in subtitles zscale tonemapx; do
    grep -qx "$f" <<< "$FILTERS" || fail "filter $f is missing"
done
pass "expected encoders and filters present"

# --- Real encoders through the tunnel, with a Windows client's paths ---
WORK=$(mktemp -d)
SERVER_PID=
cleanup() {
    if [ -n "$SERVER_PID" ]; then
        kill "$SERVER_PID" 2>/dev/null || true
        wait "$SERVER_PID" 2>/dev/null || true # its status, 143 on Windows
    fi
    cd "$ROOT" # Windows can't delete the current directory
    rm -rf "$WORK"
}
trap cleanup EXIT
mkdir -p "$WORK/bin" "$WORK/server" "$WORK/client"
(cd "$ROOT" && go build -o "$WORK/bin/ffmpeg-over-ip-server$EXE" ./cmd/server &&
    go build -o "$WORK/bin/ffmpeg-over-ip-client$EXE" ./cmd/client)
cp "$BIN/ffmpeg$EXE" "$BIN/ffprobe$EXE" "$WORK/bin/"

PORT=$((20000 + RANDOM % 10000))
echo "{\"address\": \"127.0.0.1:$PORT\", \"authSecret\": \"test-secret-key\"}" > "$WORK/config.jsonc"
if [[ "$TARGET" == win64 ]]; then
    OUT="$WORK/client/out dir"
    WIN_OUT=$(cygpath -w "$WORK/client")'\out dir'
    CONFIG=$(cygpath -w "$WORK/config.jsonc")
    INPUT="file:$WIN_OUT"'\in.mkv' # as Jellyfin passes it
    PASSLOG="$WIN_OUT"'\pass'
    # Keep Git Bash from rewriting arguments that look like paths
    export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*'
else
    # Outside Windows, "C:/out dir" is a relative path
    OUT="$WORK/client/C:/out dir"
    WIN_OUT='C:\out dir'
    CONFIG="$WORK/config.jsonc"
    INPUT="$WIN_OUT"'\in.mkv'
    PASSLOG='C:/out dir/pass' # its backslashes would reach the client unchanged
fi
mkdir -p "$OUT"

cd "$WORK/server"
"$WORK/bin/ffmpeg-over-ip-server$EXE" --config "$CONFIG" &
SERVER_PID=$!
sleep 2
kill -0 $SERVER_PID 2>/dev/null || fail "server did not start"
cd "$WORK/client"

client() {
    FFMPEG_OVER_IP_CLIENT_CONFIG="$CONFIG" "$WORK/bin/ffmpeg-over-ip-client$EXE" \
        -nostdin -loglevel error -y "$@" < /dev/null || fail "client exited with code $?: $*"
}

client -f lavfi -i testsrc=s=128x128:d=6:r=5 -f lavfi -i sine=d=6 \
    -c:v libx264 -g 5 -c:a libopus "$WIN_OUT"'\in.mkv'
[ -s "$OUT/in.mkv" ] || fail "in.mkv not written"
pass "libx264 and libopus to a drive-letter path"

client -i "$INPUT" -map 0:v -c copy -f hls -hls_time 1 \
    -hls_list_size 2 -hls_flags delete_segments \
    -hls_segment_filename "$WIN_OUT"'\seg%d.ts' "$WIN_OUT"'\out.m3u8'
grep -q '^seg5\.ts' "$OUT/out.m3u8" || fail "playlist entries aren't relative: $(cat "$OUT/out.m3u8")"
[ ! -e "$OUT/seg0.ts" ] || fail "old segments weren't deleted"
pass "HLS with relative entries and deleted segments"

# The arguments of Jellyfin's music transcodes
client -i "$INPUT" -map 0:a -c copy -f hls -hls_time 1 -hls_segment_type fmp4 \
    -hls_fmp4_init_filename "$WIN_OUT"'\music-1.mp4' \
    -hls_segment_filename "$WIN_OUT"'\music%d.mp4' "$WIN_OUT"'\music.m3u8'
[ -s "$OUT/music-1.mp4" ] || fail "the init file isn't next to the playlist: $(find "$WORK/client" -name '*music-1.mp4')"
[ -s "$OUT/music0.mp4" ] || fail "no fMP4 segments written"
if [[ "$TARGET" != win64 ]]; then # ffmpeg on Windows writes the full path
    grep -q 'EXT-X-MAP:URI="music-1\.mp4"' "$OUT/music.m3u8" ||
        fail "the init file's entry isn't relative: $(cat "$OUT/music.m3u8")"
fi
pass "fMP4 HLS with a full path for the init file"

MASTER="$WIN_OUT"'\master.m3u8'
[[ "$TARGET" == win64 ]] && MASTER=master.m3u8 # ffmpeg on Windows needs a plain name
client -i "$INPUT" -map 0:a -c copy -f hls -hls_time 1 -master_pl_name "$MASTER" \
    -hls_segment_filename "$WIN_OUT"'\variant%d.ts' "$WIN_OUT"'\variant.m3u8'
grep -q '^variant\.m3u8' "$OUT/master.m3u8" ||
    fail "no master playlist with the variant: $(find "$WORK/client" -name '*master.m3u8')"
pass "HLS master playlist"

for PASS in 1 2; do
    client -i "$INPUT" -map 0:v -c:v libvpx-vp9 -b:v 100k \
        -pass "$PASS" -passlogfile "$PASSLOG" -f webm "$WIN_OUT"'\out.webm'
    [ -s "$OUT/pass-0.log" ] || fail "pass $PASS: no log on the client"
done
[ -s "$OUT/out.webm" ] || fail "out.webm not written"
pass "two-pass libvpx-vp9"

echo ""
echo "test-bundle: ALL PASSED"
