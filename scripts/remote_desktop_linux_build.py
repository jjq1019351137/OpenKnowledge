#!/usr/bin/env python3
"""Sync desktop sources and build Wails Linux binary on remote Debian. No local Docker."""

from __future__ import annotations

import io
import os
import sys
import tarfile
from pathlib import Path

import paramiko

HOST = os.environ.get("OK_REMOTE_HOST", "192.168.10.88")
USER = os.environ.get("OK_REMOTE_USER", "jjq")
PASSWORD = os.environ.get("OK_REMOTE_PASSWORD", "")
REMOTE_DIR = os.environ.get("OK_REMOTE_DIR", "/home/jjq/OpenKnowledge")
ROOT = Path(__file__).resolve().parents[1]
DESKTOP = ROOT / "desktop"


def run(ssh: paramiko.SSHClient, cmd: str, timeout: int = 1200) -> tuple[int, str, str]:
    print(f"$ {cmd}")
    _, stdout, stderr = ssh.exec_command(cmd, timeout=timeout)
    out = stdout.read().decode("utf-8", errors="replace")
    err = stderr.read().decode("utf-8", errors="replace")
    code = stdout.channel.recv_exit_status()
    if out.strip():
        print(out[-8000:] if len(out) > 8000 else out)
    if err.strip():
        print(err[-4000:] if len(err) > 4000 else err, file=sys.stderr)
    return code, out, err


def pack_desktop() -> bytes:
    buf = io.BytesIO()
    exclude = {"node_modules", "dist", "build", ".git"}
    with tarfile.open(fileobj=buf, mode="w:gz") as tar:
        for p in DESKTOP.rglob("*"):
            if not p.is_file():
                continue
            rel = p.relative_to(DESKTOP)
            if set(rel.parts) & exclude:
                continue
            tar.add(p, arcname="desktop/" + str(rel).replace("\\", "/"))
    return buf.getvalue()


def main() -> int:
    if not PASSWORD:
        print("OK_REMOTE_PASSWORD required", file=sys.stderr)
        return 2

    ssh = paramiko.SSHClient()
    ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    ssh.connect(HOST, username=USER, password=PASSWORD, timeout=30)

    # Environment probe
    run(ssh, "uname -a; echo SESSION=$XDG_SESSION_TYPE; echo DESKTOP=$XDG_CURRENT_DESKTOP; go version 2>/dev/null || true; node -v 2>/dev/null || true; wails version 2>/dev/null || true")

    blob = pack_desktop()
    print(f"desktop archive: {len(blob)} bytes")
    run(ssh, f"mkdir -p {REMOTE_DIR}")
    sftp = ssh.open_sftp()
    remote_tar = f"{REMOTE_DIR}/desktop-src.tgz"
    with sftp.file(remote_tar, "wb") as f:
        f.write(blob)
    sftp.close()
    run(ssh, f"cd {REMOTE_DIR} && rm -rf desktop && tar -xzf desktop-src.tgz && rm -f desktop-src.tgz")

    # Install build deps (Debian) — may need sudo
    install = (
        f"echo {PASSWORD!r} | sudo -S DEBIAN_FRONTEND=noninteractive apt-get update -qq && "
        f"echo {PASSWORD!r} | sudo -S DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "
        "build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev libayatana-appindicator3-dev "
        "nodejs npm 2>/dev/null || "
        f"echo {PASSWORD!r} | sudo -S DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "
        "build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.0-dev libayatana-appindicator3-dev "
        "nodejs npm"
    )
    code, _, _ = run(ssh, install, timeout=900)
    if code != 0:
        print("apt install failed", file=sys.stderr)
        ssh.close()
        return 1

    # Ensure Go + wails
    run(
        ssh,
        "command -v go >/dev/null || ("
        "curl -fsSL https://go.dev/dl/go1.22.10.linux-amd64.tar.gz -o /tmp/go.tgz && "
        f"echo {PASSWORD!r} | sudo -S rm -rf /usr/local/go && "
        f"echo {PASSWORD!r} | sudo -S tar -C /usr/local -xzf /tmp/go.tgz"
        "); "
        "export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin; "
        "go version; "
        "command -v wails >/dev/null || go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3; "
        "wails version",
        timeout=600,
    )

    build_cmd = (
        "export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin; "
        f"cd {REMOTE_DIR}/desktop/frontend && npm install && npm run build && "
        f"cd {REMOTE_DIR}/desktop && go mod tidy && wails build"
    )
    code, out, err = run(ssh, build_cmd, timeout=1200)
    if code != 0:
        print("wails build failed", file=sys.stderr)
        ssh.close()
        return 1

    run(ssh, f"ls -la {REMOTE_DIR}/desktop/build/bin/ || ls -la {REMOTE_DIR}/desktop/build/")
    run(
        ssh,
        "echo SESSION=$XDG_SESSION_TYPE; echo DESKTOP=$XDG_CURRENT_DESKTOP; "
        "gnome-shell --version 2>/dev/null || true; "
        "echo WAYLAND=$WAYLAND_DISPLAY",
    )

    print("\n=== REMOTE LINUX DESKTOP BUILD DONE ===")
    print(f"Binary under {REMOTE_DIR}/desktop/build/bin/")
    print("GUI tray/menu must be verified on the Debian graphical session.")
    ssh.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
