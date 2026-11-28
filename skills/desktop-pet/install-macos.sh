#!/bin/sh
# Prepare the signed bundle. Pairing is requested only after this prints its path.
set -eu

fail() { echo "$1" >&2; exit 1; }
station=${1%/}
valid_app() {
  [ -x "$1/Contents/MacOS/BlueStarPet" ] &&
    [ "$(/usr/bin/plutil -extract CFBundleIdentifier raw -o - "$1/Contents/Info.plist" 2>/dev/null)" = world.bluestar.pet ]
}
get() {
  case "$1" in
    https://*) protocol='=https' ;;
    http://*)
      printf '%s\n' "$1" | /usr/bin/grep -Eq '^http://(localhost|127\.0\.0\.1|\[::1\])(:[0-9]+)?/' ||
        fail '只有本机观察站可使用 HTTP。'
      protocol='=http,https' ;;
    *) fail '观察站和发行地址须使用 HTTPS，本机可使用 HTTP。' ;;
  esac
  /usr/bin/curl --fail --silent --show-error --location --retry 2 --connect-timeout 12 \
    --proto "$protocol" --proto-redir '=https' --output "$2" -- "$1"
}

parent="$HOME/Applications"
app="$parent/BlueStarPet.app"
# Prefer the managed copy after a one-time migration from a portable install.
for existing in "$app" /Applications/BlueStarPet.app; do
  if valid_app "$existing" && [ -f "$existing/Contents/Resources/app-update.yml" ]; then printf '%s\n' "$existing"; exit 0; fi
done
for existing in "$app" /Applications/BlueStarPet.app; do
  if valid_app "$existing"; then printf '%s\n' "$existing"; exit 0; fi
done
[ ! -e "$app" ] || fail '个人应用程序目录中有一个不完整的 BlueStarPet.app，请先处理该目录。'
case "$(/usr/bin/uname -m)" in
  arm64) target=darwin-arm64 ;;
  x86_64)
    target=darwin-x64
    if [ "$(/usr/sbin/sysctl -in hw.optional.arm64)" = 1 ]; then target=darwin-arm64; fi ;;
  *) fail '此 Mac 的处理器尚无桌宠发行包。' ;;
esac

mkdir -p "$parent"
stage=$(mktemp -d "$parent/.blue-star-pet.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
trap 'exit 1' HUP INT TERM
get "$station/desktop-downloads.json" "$stage/manifest"
index=0
url=''
while entry=$(/usr/bin/plutil -extract "$index.target" raw -o - "$stage/manifest" 2>/dev/null); do
  if [ "$entry" = "$target" ]; then
    url=$(/usr/bin/plutil -extract "$index.url" raw -o - "$stage/manifest")
    break
  fi
  index=$((index + 1))
done
[ -n "$url" ] || fail "观察站尚未发布 $target 桌宠。"
case "$url" in /*) url="$station$url" ;; esac
get "$url.sha256" "$stage/checksum"
get "$url" "$stage/client.zip"
expected=$(cat "$stage/checksum")
actual=$(/usr/bin/shasum -a 256 "$stage/client.zip")
[ "$expected" = "${actual%% *}" ] || fail '桌宠安装包 SHA-256 校验失败，请重试。'
/usr/bin/ditto -x -k "$stage/client.zip" "$stage/unpacked"
bundle="$stage/unpacked/BlueStarPet.app"
valid_app "$bundle" || fail '发行包中缺少蓝星桌宠。'
/usr/bin/codesign --verify --deep --strict "$bundle"
# Destination is the parent so two simultaneous installs cannot nest bundles.
/bin/mv -n "$bundle" "$parent/"
valid_app "$app" || fail '桌宠未能安装到个人应用程序目录。'
printf '%s\n' "$app"
