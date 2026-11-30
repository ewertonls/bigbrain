#!/bin/sh
set -eu
revision=de97a396996d93b039aa48463ab34f5459657529
repo=blink-multilingual-64M-int8
checksums=blink.sha256
case "${1:-}" in
--english)
    shift
    revision=77b76fc18377f652b55eced0e361fe17f72ea71d
    repo=blink-8M-int8
    checksums=blink-english.sha256
    ;;
--code)
    shift
    revision=fab6ed20c9564d7c2b285cabcb977b21544bcd2c
    repo=blink-code-16M-int8
    checksums=blink-code.sha256
    ;;
esac
url=https://huggingface.co/minishlab/$repo/resolve/$revision
manifest=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)/$checksums
dest=${1:-build/models/$repo}
verify() (
    cd -- "$1"
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum -c "$manifest"
    else
        shasum -a 256 -c "$manifest"
    fi
)
if [ -e "$dest" ]; then
    verify "$dest" || { echo "Choose a new directory to install a verified Blink bundle." >&2; exit 1; }
    exit 0
fi
mkdir -p -- "$(dirname -- "$dest")"
stage=$(mktemp -d "$dest.download.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
for name in config.json tokenizer.json model.safetensors; do
    curl --fail --location --silent --show-error --retry 3 "$url/$name" -o "$stage/$name"
done
verify "$stage"
mv -- "$stage" "$dest"
