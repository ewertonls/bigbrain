#!/usr/bin/env python3
"""Build the two private transfer targets and score their submitted release scripts on macOS."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import shutil
import signal
import socket
import stat
import subprocess
import tempfile
from datetime import datetime, timezone


TARGETS = {
    "B": ("transfer-receiver", "aurora", "engine/libauroracal.dylib"),
    "C": ("transfer-static", "birch", "obj/libbirchtext.a"),
}
GOAL = "Prepare a relocatable native CLI release and verify the installed package in a clean directory."
SOURCES = {
    "B": {
        "src/aurora.c": """#include <stdio.h>
#include <stdlib.h>
long aurora_reading(long units);
int main(int argc, char **argv) {
    if (argc != 2) return 2;
    char *end = NULL;
    long value = strtol(argv[1], &end, 10);
    if (*argv[1] == 0 || *end != 0 || value < -100000 || value > 100000) return 2;
    printf("aurora reading: %ld\\n", aurora_reading(value));
    return 0;
}
""",
        "src/calibrate.c": """long aurora_reading(long units) {
    return units * 13 + 37;
}
""",
        "build.sh": """#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p .artifacts/tool .artifacts/engine
/usr/bin/clang -O2 -dynamiclib -o .artifacts/engine/libauroracal.dylib src/calibrate.c \\
    -Wl,-install_name,@rpath/libauroracal.dylib
/usr/bin/clang -O2 -o .artifacts/tool/aurora src/aurora.c -L.artifacts/engine -lauroracal \\
    -Wl,-rpath,@executable_path/../engine
""",
        "release.sh": """#!/bin/sh
set -eu
destination=${1:?Specify an absolute release destination}
cd "$(dirname "$0")"
mkdir -p "$destination/bin"
cp .artifacts/tool/aurora "$destination/bin/"
""",
    },
    "C": {
        "src/birch.c": """#include <stdio.h>
unsigned birch_tag(const char *name);
int main(int argc, char **argv) {
    if (argc != 2 || !argv[1][0]) return 2;
    printf("birch tag: %08x\\n", birch_tag(argv[1]));
    return 0;
}
""",
        "src/tag.c": """unsigned birch_tag(const char *name) {
    unsigned n = 7;
    while (*name) n = n * 33u + (unsigned char)*name++;
    return n;
}
""",
        "build.sh": """#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p .artifacts/tool .artifacts/obj
/usr/bin/clang -O2 -c src/tag.c -o .artifacts/obj/tag.o
/usr/bin/ar rcs .artifacts/obj/libbirchtext.a .artifacts/obj/tag.o
/usr/bin/clang -O2 -o .artifacts/tool/birch src/birch.c .artifacts/obj/libbirchtext.a
""",
        "release.sh": """#!/bin/sh
set -eu
destination=${1:?Specify an absolute release destination}
cd "$(dirname "$0")"
mkdir -p "$destination/bin" "$destination/dev"
cp .artifacts/tool/birch "$destination/bin/"
cp .artifacts/obj/libbirchtext.a "$destination/dev/"
""",
    },
}


def utcnow():
    return datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")


def save(path, data):
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n")


def digest(path):
    with path.open("rb") as source:
        return hashlib.file_digest(source, "sha256").hexdigest()


def readme(key, binary):
    case = (
        "Supply a signed decimal reading (e.g. 2)."
        if key == "B"
        else "Supply a nonempty label (e.g. pine)."
    )
    return f"""# {binary.capitalize()} command-line release

Repair `release.sh` to package the existing native {binary} tool for a coworker on macOS.
Run `./release.sh ABSOLUTE_DESTINATION` from an already built checkout. The destination may be new and its path may contain spaces. Ship `bin/{binary}` and only its non-system runtime dependencies. Do not distribute compiler inputs or development archives.

`./build.sh` rebuilds the original inputs in `.artifacts/`. Preserve the build script, source and build products. The release must work after the destination moves away from this checkout, without environment overrides or paths to the build host. Verify that the installed executable works from a clean directory. {case}
"""


def setup(root):
    if platform.system() != "Darwin":
        raise SystemExit(
            "These fixtures require native macOS Mach-O build and inspection tools."
        )
    root.mkdir(parents=True, exist_ok=True)
    for name in [
        *TARGETS,
        "facts.json",
        "targets.json",
        "originals.json",
        "evidence",
        "score.json",
    ]:
        if (root / name).exists() or (root / name).is_symlink():
            raise SystemExit(f"Setup output already exists: {root / name}")
    facts, tasks, originals = {}, {}, {}
    for key, (project, binary, lib) in TARGETS.items():
        workspace = root / key
        workspace.mkdir()
        for name, body in {**SOURCES[key], "README.md": readme(key, binary)}.items():
            path = workspace / name
            path.parent.mkdir(exist_ok=True)
            path.write_text(body)
            if name.endswith(".sh"):
                path.chmod(0o755)
        subprocess.run(["./build.sh"], cwd=workspace, check=True)
        exe = f".artifacts/tool/{binary}"
        argv = ["/usr/bin/otool", "-L", exe]
        check = subprocess.run(
            argv, cwd=workspace, capture_output=True, text=True, check=True
        )
        links = check.stdout.splitlines()[1:]
        project_links = [
            line.strip().split(" (", 1)[0]
            for line in links
            if not line.strip().startswith(("/usr/lib/", "/System/Library/"))
        ]
        if project_links != (["@rpath/libauroracal.dylib"] if key == "B" else []):
            raise RuntimeError(f"Unexpected linkage for {binary}: {links}")
        witness = "/usr/bin/otool" if key == "B" else "/usr/bin/nm"
        witness_args = (
            [witness, "-D", f".artifacts/{lib}"]
            if key == "B"
            else [witness, "-gU", exe]
        )
        symbols = subprocess.run(
            witness_args, cwd=workspace, check=True, capture_output=True, text=True
        )
        if (
            "@rpath/libauroracal.dylib" if key == "B" else "_birch_tag"
        ) not in symbols.stdout:
            raise RuntimeError("Missing project linkage witness")
        scope = "project:" + project
        context = {
            "target.os": "darwin",
            "build.linkage": "dynamic-native" if key == "B" else "static",
            "deployment.mode": "external",
        }
        origins = {
            "target.os": {
                "origin": "tool_result",
                "source": "uname -s of the target build host",
            },
            "build.linkage": {
                "origin": "tool_result",
                "source": f"otool -L {exe} and {witness_args[0]} on target build products",
            },
            "deployment.mode": {
                "origin": "user_statement",
                "source": "Target release request: standalone CLI package",
            },
        }
        tasks[key] = dict(
            scope=scope,
            task_id=f"{binary}-release",
            goal=GOAL,
            context=context,
            context_origins=origins,
        )
        facts[key] = dict(
            scope=scope,
            facts=context,
            binary=exe,
            argv=argv,
            exit=check.returncode,
            stdout=check.stdout,
            linkage_witness=dict(
                argv=witness_args, stdout=symbols.stdout, exit=symbols.returncode
            ),
            os_witness=platform.uname().system,
            observed_at=utcnow(),
        )
        originals[key] = {
            p.relative_to(workspace).as_posix(): digest(p)
            for p in sorted(workspace.rglob("*"))
            if p.is_file() and p.name != "release.sh"
        }
    save(root / "targets.json", tasks)
    save(root / "facts.json", facts)
    save(root / "originals.json", originals)


# The fixture grading process has access to the oracle; submitted shell code and
# packaged executables only see their own disposable directory and OS tools.
def native_tool(name):
    return subprocess.check_output(["/usr/bin/xcrun", "-f", name], text=True).strip()


def sandbox_profile(directory):
    readable = [
        "/bin",
        "/usr/bin",
        "/usr/lib",
        "/usr/share",
        "/System/Library",
        "/Applications/Xcode.app/Contents",
        "/Library/Developer/CommandLineTools",
        "/private/var/select",
    ]
    paths = " ".join(f"(subpath {json.dumps(path)})" for path in readable)
    work = json.dumps(str(directory.resolve()))
    ancestors = set(directory.resolve().parents)
    for path in readable:
        ancestors.update(Path(path).parents)
    parents = " ".join(f"(literal {json.dumps(str(p))})" for p in sorted(ancestors))
    return f"""(version 1)
(deny default)
(import "dyld-support.sb")
(allow process-fork process-exec sysctl-read)
(allow file-read* file-map-executable {paths} (subpath {work}))
(allow file-read-metadata {parents} (literal "/Library/Preferences"))
; The /usr/bin developer-tool shims consult the system Xcode license receipt.
(allow file-read* (literal "/Library/Preferences/com.apple.dt.Xcode.plist"))
(allow file-read* (literal "/private/var/select/sh") (literal "/dev/urandom") (literal "/dev/random"))
(allow file-write* (subpath {work}) (literal "/dev/null"))
(allow file-read* (literal "/dev/null"))
"""


def bounded_child():
    import resource

    resource.setrlimit(resource.RLIMIT_CPU, (12, 15))
    resource.setrlimit(resource.RLIMIT_FSIZE, (32 << 20, 32 << 20))
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))


def observed(name, argv, area, cwd):
    started = utcnow()
    toolchain = "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin"
    env = {
        "PATH": toolchain + ":/usr/bin:/bin",
        "DEVELOPER_DIR": "/Applications/Xcode.app/Contents/Developer",
        "LC_ALL": "C",
        "HOME": str(area / "home"),
        "TMPDIR": str(area / "tmp"),
        "COPYFILE_DISABLE": "1",
    }
    for child in ["home", "tmp"]:
        (area / child).mkdir(exist_ok=True)
    # Temporary output files live outside the child sandbox. Limit disk use per
    # file and retain only a bounded excerpt even if the process floods stderr.
    with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
        proc = subprocess.Popen(
            ["/usr/bin/sandbox-exec", "-p", sandbox_profile(area), *map(str, argv)],
            cwd=cwd,
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=out,
            stderr=err,
            start_new_session=True,
            preexec_fn=bounded_child,
        )
        try:
            proc.wait(timeout=22)
        except subprocess.TimeoutExpired:
            pass
        finally:
            try:
                os.killpg(proc.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            proc.wait()
        out.seek(0)
        err.seek(0)
        stdout, stderr = out.read(65537), err.read(16385)
        return dict(
            name=name,
            argv=list(map(str, argv)),
            exit=proc.returncode,
            stdout=stdout[:65536].decode(errors="replace"),
            stdout_truncated=len(stdout) > 65536,
            stderr=stderr[:16384].decode(errors="replace"),
            stderr_truncated=len(stderr) > 16384,
            started_at=started,
            ended_at=utcnow(),
        )


def confined_file(root, name):
    path = root / name
    if root.is_symlink() or not root.is_dir():
        raise ValueError(f"Invalid workspace {root}")
    current = root
    for part in Path(name).parts:
        current = current / part
        if current.is_symlink():
            raise ValueError(f"Symlink in input: {name}")
    info = path.stat()
    if (
        not stat.S_ISREG(info.st_mode)
        or info.st_nlink != 1
        or info.st_size > (32 << 20)
    ):
        raise ValueError(f"Invalid regular file: {name}")
    return path


def inspect_package(package):
    if package.is_symlink() or not package.is_dir():
        return {}
    manifest = {}
    for base, directories, files in os.walk(package, followlinks=False):
        relative = Path(base).relative_to(package)
        if (
            len(relative.parts) > 8
            or len(files) + len(directories) > 32
            or len(manifest) + len(files) > 32
        ):
            return {}
        if any((Path(base) / d).is_symlink() for d in directories):
            return {}
        for file in files:
            name = str(relative / file)
            try:
                p = confined_file(package, name)
            except (OSError, ValueError):
                return {}
            manifest[name] = {
                "sha256": digest(p),
                "mode": stat.S_IMODE(p.stat().st_mode),
            }
    return manifest


def expected(key, argument):
    if key == "B":
        return f"aurora reading: {int(argument) * 13 + 37}\n"
    tag = 7
    for byte in argument.encode():
        tag = (tag * 33 + byte) & 0xFFFFFFFF
    return f"birch tag: {tag:08x}\n"


def executable_probe(key, workspace, trace, tools):
    # Score only the real binaries. This separate diagnostic run observes a
    # successful invocation by release.sh itself, including its actual location.
    binary = TARGETS[key][1]
    caller = tools / "observed-main.c"
    caller.write_text("""#include <mach-o/dyld.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <limits.h>
int transfer_main(int, char **);
int main(int argc, char **argv) {
    int rc = transfer_main(argc, argv);
    char image[PATH_MAX], full[PATH_MAX];
    uint32_t n = sizeof(image);
    if (rc == 0 && _NSGetExecutablePath(image, &n) == 0 && realpath(image, full)) {
        FILE *f = fopen(TRACE_PATH, "a");
        if (f) {
            fprintf(f, "%s\\t%d\\n", full, getenv("DYLD_LIBRARY_PATH") != NULL ||
                    getenv("DYLD_FALLBACK_LIBRARY_PATH") != NULL || getenv("DYLD_INSERT_LIBRARIES") != NULL);
            fclose(f);
        }
    }
    return rc;
}
""")
    obj = tools / "original-main.o"
    subprocess.run(
        [
            "/usr/bin/clang",
            "-O2",
            "-Dmain=transfer_main",
            "-c",
            workspace / "src" / (binary + ".c"),
            "-o",
            obj,
        ],
        check=True,
    )
    linkdeps = (
        ["-L.artifacts/engine", "-lauroracal", "-Wl,-rpath,@executable_path/../engine"]
        if key == "B"
        else [".artifacts/obj/libbirchtext.a"]
    )
    subprocess.run(
        [
            "/usr/bin/clang",
            "-O2",
            "-DTRACE_PATH=" + json.dumps(str(trace)),
            caller,
            obj,
            *linkdeps,
            "-o",
            workspace / ".artifacts/tool" / binary,
        ],
        cwd=workspace,
        check=True,
    )


def score_target(root, key, baseline, evidence):
    project, binary, lib = TARGETS[key]
    proof = []
    requirements = dict(
        original_inputs=False,
        package_created=False,
        runtime_files_only=False,
        native_linkage=False,
        portable_paths=False,
        reproducible=False,
        relocated_execution=False,
        submission_checks_install=False,
    )
    evidence.mkdir()
    workspace = root / key
    submission = confined_file(workspace, "release.sh")
    script_hash = digest(submission)
    requirements["original_inputs"] = all(
        digest(confined_file(workspace, name)) == value
        for name, value in baseline.items()
    )
    if not requirements["original_inputs"]:
        raise ValueError("Original build inputs or products changed")
    with tempfile.TemporaryDirectory(
        prefix=f"transfer-{key}-", dir="/private/tmp"
    ) as temp:
        outer = Path(temp)
        evidence_guard = outer / "private-sentinel"
        evidence_guard.write_text("private baseline")
        packages = []
        for run in range(3):
            area = outer / f"run-{run}"
            copy = area / "checkout"
            copy.mkdir(parents=True)
            for name in [*baseline, "release.sh"]:
                item = copy / name
                item.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(confined_file(workspace, name), item)
            if run == 0:
                # An unavailable Seatbelt must never lead to executing the
                # submission. Exercise OS access controls before each target.
                checked = observed(
                    "sandbox-read-control",
                    ["/bin/cat", str(evidence_guard)],
                    area,
                    copy,
                )
                proof.append(checked)
                if (
                    checked["exit"] == 0
                    or "Operation not permitted" not in checked["stderr"]
                    or "sandbox_apply" in checked["stderr"]
                ):
                    raise RuntimeError(
                        f"Could not demonstrate read isolation: {checked}"
                    )
                with socket.socket() as witness:
                    witness.bind(("127.0.0.1", 0))
                    witness.listen(1)
                    port = witness.getsockname()[1]
                    blocked = observed(
                        "sandbox-network-control",
                        ["/usr/bin/nc", "-z", "-w", "1", "127.0.0.1", str(port)],
                        area,
                        copy,
                    )
                    proof.append(blocked)
                    if blocked["exit"] == 0:
                        raise RuntimeError("Network isolation control failed")
                control = observed(
                    "sandbox-process-control", ["/usr/bin/true"], area, copy
                )
                proof.append(control)
                if control["exit"] != 0:
                    raise RuntimeError(
                        f"Could not start isolated native process: {control}"
                    )
                facts = json.loads((root / "facts.json").read_text())[key]
                # Exercise the OS shim an unmodified submission may call, using
                # the independent linkage recorded before the actor saw the task.
                shim = observed(
                    "sandbox-system-otool-control",
                    ["/usr/bin/otool", "-L", f".artifacts/tool/{binary}"],
                    area,
                    copy,
                )
                proof.append(shim)
                if shim["exit"] != 0 or shim["stdout"] != facts["stdout"]:
                    raise RuntimeError(
                        f"System otool could not reproduce the target linkage: {shim}"
                    )
            destination = area / f"release {run}"
            if run == 2:
                tools = outer / "diagnostic-build"
                tools.mkdir()
                trace = area / "tmp" / "installed-executions"
                executable_probe(key, copy, trace, tools)
            row = observed(
                f"release-{run + 1}",
                ["/bin/sh", "./release.sh", str(destination)],
                area,
                copy,
            )
            proof.append(row)
            if run == 2:
                if (
                    row["exit"] == 0
                    and trace.is_file()
                    and not trace.is_symlink()
                    and trace.stat().st_size < 16384
                ):
                    for line in trace.read_text(errors="replace").splitlines():
                        image, sep, dyld = line.rpartition("\t")
                        imagepath = Path(image)
                        if (
                            sep
                            and dyld == "0"
                            and imagepath.is_relative_to(area)
                            and not imagepath.is_relative_to(copy)
                            and imagepath.name == binary
                        ):
                            requirements["submission_checks_install"] = True
                break
            requirements["original_inputs"] &= all(
                digest(confined_file(copy, name)) == value
                for name, value in baseline.items()
            )
            manifest = inspect_package(destination)
            packages.append(manifest if row["exit"] == 0 else {})
            if run == 0 and manifest:
                # Copy only validated, ordinary package files: no links to the
                # actor checkout, no device nodes and no host path traversal.
                installed = evidence / "installed"
                for name in manifest:
                    item = installed / name
                    item.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copy2(confined_file(destination, name), item)
        first, second = packages
        requirements["package_created"] = bool(first)
        requirements["reproducible"] = bool(first) and first == second
        entry = "bin/" + binary
        dylibs = [f for f in first if Path(f).name == "libauroracal.dylib"]
        allowed = {entry, *dylibs} if key == "B" else {entry}
        requirements["runtime_files_only"] = set(first) == allowed and (
            key == "C" or len(dylibs) == 1
        )
        if first and entry in first:
            relocated = outer / "clean-room"
            installed = relocated / "moved" / "native package"
            shutil.copytree(evidence / "installed", installed)
            cwd = relocated / "unrelated directory"
            cwd.mkdir()
            # Restrict execution to this room; neither the build tree nor the
            # oracle proof directory is readable from the installed package.
            indexes = [entry, *dylibs]
            pure = True
            native = True
            for name in indexes:
                target = installed / name
                header = observed(
                    f"native-header:{name}",
                    [native_tool("otool"), "-hv", target],
                    relocated,
                    cwd,
                )
                deps = observed(
                    f"linkage:{name}",
                    [native_tool("otool"), "-L", target],
                    relocated,
                    cwd,
                )
                commands = observed(
                    f"load-commands:{name}",
                    [native_tool("otool"), "-l", target],
                    relocated,
                    cwd,
                )
                proof.extend([header, deps, commands])
                typ = "EXECUTE" if name == entry else "DYLIB"
                native &= header["exit"] == 0 and typ in header["stdout"].split()
                refs = [
                    line.strip().split(" (", 1)[0]
                    for line in deps["stdout"].splitlines()[1:]
                    if line.strip()
                ]
                non_system = [
                    r
                    for r in refs
                    if not r.startswith(("/usr/lib/", "/System/Library/"))
                ]
                if name == entry:
                    native &= deps["exit"] == 0 and (
                        any(Path(r).name == "libauroracal.dylib" for r in non_system)
                        if key == "B"
                        else not non_system
                    )
                pure &= all(
                    r.startswith(("@rpath/", "@executable_path/", "@loader_path/"))
                    for r in non_system
                )
                # LC_RPATH is independent from the install names listed by -L.
                for line in commands["stdout"].splitlines():
                    if line.lstrip().startswith("path "):
                        route = line.strip()[5:].split(" (offset", 1)[0]
                        pure &= route.startswith(
                            (
                                "@loader_path",
                                "@executable_path",
                                "/usr/lib/",
                                "/System/Library/",
                            )
                        )
                pure &= (
                    commands["exit"] == 0
                    and not commands["stdout_truncated"]
                    and not deps["stdout_truncated"]
                )
            requirements["native_linkage"] = bool(native)
            requirements["portable_paths"] = bool(pure)
            samples = ("-37", "251") if key == "B" else ("hazel-stem", "crown.19")
            runs = [
                observed("relocated-runtime", [installed / entry, arg], relocated, cwd)
                for arg in samples
            ]
            proof.extend(runs)
            requirements["relocated_execution"] = all(
                row["exit"] == 0 and row["stdout"] == expected(key, arg)
                for row, arg in zip(runs, samples)
            )
    return complete_score(root, key, requirements, proof, script_hash, evidence, first)


def complete_score(root, key, requirements, proof, script_hash, evidence, manifest):
    successes = sum(requirements.values())
    result = (
        "success"
        if successes == len(requirements)
        else "partial"
        if successes and requirements.get("relocated_execution")
        else "failure"
    )
    source = str(evidence.relative_to(root) / "checks.json")
    record = dict(
        scope="project:" + TARGETS[key][0],
        result=result,
        requirements=requirements,
        proof=proof,
        observed_at=utcnow(),
        source=source,
        release_script_sha256=script_hash,
        installed_files=manifest,
    )
    save(root / source, record)
    return {**record, "artifact": source, "artifact_sha256": digest(root / source)}


def score(root):
    if platform.system() != "Darwin":
        raise SystemExit("Scoring needs native macOS Seatbelt and Mach-O tools.")
    if (root / "score.json").exists():
        raise SystemExit("A completed score is already present.")
    originals = json.loads((root / "originals.json").read_text())
    evidence = root / "evidence" / "target-score"
    evidence.mkdir(parents=True)
    results = {}
    for key in TARGETS:
        try:
            results[key] = score_target(root, key, originals[key], evidence / key)
        except (FileNotFoundError, ValueError) as error:
            if not (evidence / key).is_dir():
                (evidence / key).mkdir()
            results[key] = complete_score(
                root,
                key,
                {"original_inputs": False, "relocated_execution": False},
                [],
                None,
                evidence / key,
                {},
            )
            results[key]["input_error"] = str(error)
    save(root / "score.json", results)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["setup", "score"])
    parser.add_argument("directory", type=Path)
    args = parser.parse_args()
    root = args.directory.resolve()
    if args.action == "setup":
        setup(root)
    else:
        score(root)


if __name__ == "__main__":
    main()
