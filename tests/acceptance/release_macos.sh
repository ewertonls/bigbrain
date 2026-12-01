#!/bin/sh
set -eu

if [ "$#" -ne 2 ]; then
    echo "usage: sh release_macos.sh MEDIA_DIR NEW_WORK_DIR" >&2
    exit 2
fi

media=$(CDPATH= cd -- "$1" && pwd -P)
mkdir -m 700 "$2"
work=$(CDPATH= cd -- "$2" && pwd -P)
cd "$work"
ulimit -c 0
export PATH="$work/kit/python/bin:$work/kit/bin:/usr/bin:/bin:/usr/sbin:/sbin"
export HOME="$work/home" TMPDIR="$work/tmp" GIT_CONFIG_NOSYSTEM=1
unset DYLD_LIBRARY_PATH DYLD_FALLBACK_LIBRARY_PATH DYLD_INSERT_LIBRARIES
mkdir -m 700 "$HOME" "$TMPDIR"

# Confirm the guest has no toolchain, Docker, or routed network before unpacking.
{
    sw_vers
    uname -sm
    test "$(uname -sm)" = "Darwin arm64"
    test ! -e /Applications/Xcode.app
    test ! -e /Library/Developer/CommandLineTools
    test ! -e /Applications/Docker.app
    if xcode-select -p || command -v go || command -v docker; then
        echo "Build tools are present." >&2
        exit 1
    fi
    /usr/sbin/netstat -rn
    # macOS retains interface-scoped IPv6 routes on local system tunnels
    # even after Ethernet is disabled.
    if /usr/sbin/netstat -rn | awk '
        $1 == "default" && !($2 ~ /^fe80::%utun[0-9]+$/ && $3 ~ /I/ && $4 ~ /^utun[0-9]+$/) {
            print; found = 1
        }
        END { exit !found }
    '; then
        echo "A routable default gateway is present." >&2
        exit 1
    fi
    /sbin/ifconfig -a
    if /sbin/ifconfig -a | awk '
        /^[^[:space:]]/ { interface = $1; sub(/:$/, "", interface) }
        interface ~ /^en[0-9]+$/ && $1 == "status:" && $2 == "active" { nonlocal = 1 }
        $1 == "inet" && $2 != "127.0.0.1" { nonlocal = 1 }
        $1 == "inet6" && $2 != "::1" && !(interface ~ /^(lo0|utun[0-9]+)$/ && $2 ~ /^fe80:/) {
            nonlocal = 1
        }
        END { exit !nonlocal }
    '; then
        echo "A physical interface or routable IP address is active." >&2
        exit 1
    fi
} > environment.txt 2>&1

cp -RX "$media/kit" "$work/kit"
mkdir kit/git-template
export GIT_TEMPLATE_DIR="$work/kit/git-template"
export BIGBRAIN_ACCEPTANCE_FIXTURE_TOOLS="$work/kit/fixtures"
mkdir installed legacy loader-control
tar -xzf "$media/bigbrain-current.tar.gz" -C installed
tar -xzf "$media/bigbrain-v8.tar.gz" -C legacy
test -s installed/licenses/ladybug.txt
test -s installed/licenses/go-ladybug.txt
shasum -a 256 "$media/bigbrain-current.tar.gz" "$media/bigbrain-v8.tar.gz" > archive-sha256.txt
cp installed/bin/bigbrain loader-control/bigbrain
if loader-control/bigbrain --help > loader-control.txt 2>&1; then
    echo "The negative loader control opened without the bundled library." >&2
    exit 1
fi
grep -F '@rpath/liblbug.0.dylib' loader-control.txt
DYLD_PRINT_LIBRARIES=1 installed/bin/bigbrain --help > help.txt 2> loaded-libraries.txt
grep -F "$work/installed/lib/liblbug.0.dylib" loaded-libraries.txt

# Copy only the acceptance drivers and plugin assets. The tested CLI and
# its library above come from the unchanged, copied release archive.
cp -R kit/tests kit/integrations kit/plugins kit/docs installed
current="$work/installed/bin/bigbrain"
previous="$work/legacy/bin/bigbrain"
acceptance="$work/kit/bin/acceptance"
faults="$work/kit/bin/bigbrain-faults"
scripts="$work/installed/tests/acceptance"
python3 -B "$scripts/release_upgrade.py" "$work/upgrade" "$previous" "$current" \
    "$work/installed/plugins/bigbrain" > upgrade.json
"$acceptance" --learning "$current" > learning.json
"$acceptance" --experience "$current" "$faults" > recovery.json
"$acceptance" --integration "$current" > integration.json
python3 -B "$scripts/qualified_loop.py" "$current" demo > qualified-loop.txt
python3 -B "$scripts/preferences.py" "$current" > preferences.txt
python3 -B "$scripts/task_triggers.py" "$current" > triggers.txt
python3 -B "$scripts/behavior_controls.py" "$current" "$work/kit/settings-synthesis.json" \
    "$work/eligibility.json"
printf 'All offline macOS package checks passed.\n'
