#!/usr/bin/env python3
"""Remote Docker build & acceptance on a LAN host. Does not use local Docker."""

from __future__ import annotations

import io
import os
import sys
import tarfile
import time
from pathlib import Path

import paramiko

HOST = os.environ.get("OK_REMOTE_HOST", "192.168.10.88")
USER = os.environ.get("OK_REMOTE_USER", "jjq")
PASSWORD = os.environ.get("OK_REMOTE_PASSWORD", "")
REMOTE_DIR = os.environ.get("OK_REMOTE_DIR", "/home/jjq/OpenKnowledge")
ROOT = Path(__file__).resolve().parents[1]

EXCLUDE_DIRS = {
    "node_modules",
    ".git",
    "data",
    "data-p2",
    "dist",
    "__pycache__",
    ".idea",
    ".vscode",
}
EXCLUDE_SUFFIXES = {".exe", ".db", ".db-wal", ".db-shm", ".log"}


def should_exclude(path: Path) -> bool:
    parts = set(path.parts)
    if parts & EXCLUDE_DIRS:
        return True
    if path.suffix.lower() in EXCLUDE_SUFFIXES:
        return True
    return False


def make_tarball() -> bytes:
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tar:
        for p in ROOT.rglob("*"):
            if not p.is_file():
                continue
            rel = p.relative_to(ROOT)
            if should_exclude(rel):
                continue
            tar.add(p, arcname=str(rel).replace("\\", "/"))
    return buf.getvalue()


def run(ssh: paramiko.SSHClient, cmd: str, timeout: int = 600) -> tuple[int, str, str]:
    print(f"$ {cmd}")
    stdin, stdout, stderr = ssh.exec_command(cmd, timeout=timeout)
    out = stdout.read().decode("utf-8", errors="replace")
    err = stderr.read().decode("utf-8", errors="replace")
    code = stdout.channel.recv_exit_status()
    if out.strip():
        print(out)
    if err.strip():
        print(err, file=sys.stderr)
    return code, out, err


def docker(cmd: str) -> str:
    """Run docker via sg so freshly-added docker group is effective over SSH."""
    escaped = cmd.replace("'", "'\"'\"'")
    return f"sg docker -c '{escaped}'"


def main() -> int:
    if not PASSWORD:
        print("OK_REMOTE_PASSWORD is required", file=sys.stderr)
        return 2

    print(f"Connecting {USER}@{HOST} ...")
    ssh = paramiko.SSHClient()
    ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    ssh.connect(HOST, username=USER, password=PASSWORD, timeout=30)

    code, out, _ = run(
        ssh,
        docker("docker --version && (docker compose version || docker-compose --version)"),
    )
    if code != 0:
        print("Docker not available on remote", file=sys.stderr)
        ssh.close()
        return 1

    print("Packing project (excluding node_modules/data/...)")
    blob = make_tarball()
    print(f"Archive size: {len(blob)} bytes")

    run(ssh, f"rm -rf {REMOTE_DIR} && mkdir -p {REMOTE_DIR}")
    sftp = ssh.open_sftp()
    remote_tar = f"{REMOTE_DIR}/openknowledge.tgz"
    with sftp.file(remote_tar, "wb") as f:
        f.write(blob)
    sftp.close()

    code, _, _ = run(ssh, f"cd {REMOTE_DIR} && tar -xzf openknowledge.tgz && rm -f openknowledge.tgz")
    if code != 0:
        ssh.close()
        return 1

    # Ensure data dir exists for volume mount
    run(ssh, f"mkdir -p {REMOTE_DIR}/data")

    # Build & start
    code, _, _ = run(
        ssh,
        docker(
            f"cd {REMOTE_DIR}/deploy && docker compose down --remove-orphans 2>/dev/null; "
            f"docker compose up --build -d"
        ),
        timeout=1200,
    )
    if code != 0:
        code, _, _ = run(
            ssh,
            docker(
                f"cd {REMOTE_DIR}/deploy && docker-compose down --remove-orphans 2>/dev/null; "
                f"docker-compose up --build -d"
            ),
            timeout=1200,
        )
    if code != 0:
        print("docker compose failed", file=sys.stderr)
        run(ssh, docker(f"cd {REMOTE_DIR}/deploy && docker compose logs --tail=100"))
        ssh.close()
        return 1

    # Wait for health
    healthy = False
    for _ in range(30):
        code, out, _ = run(ssh, "curl -sf http://127.0.0.1:8080/api/v1/health")
        if code == 0 and '"status"' in out:
            healthy = True
            break
        time.sleep(2)
    if not healthy:
        print("health check failed", file=sys.stderr)
        run(ssh, docker(f"cd {REMOTE_DIR}/deploy && docker compose ps && docker compose logs --tail=80"))
        ssh.close()
        return 1

    # SPA root (frontend bundled in image)
    code, spa, _ = run(ssh, "curl -sf http://127.0.0.1:8080/")
    if code != 0 or "<html" not in spa.lower():
        print("SPA / check failed (frontend not served)", file=sys.stderr)
        ssh.close()
        return 1

    # Create API key inside container
    code, key_out, _ = run(
        ssh,
        docker(
            'docker exec openknowledge openknowledge key create --device "docker-remote" --platform linux'
        ),
    )
    if code != 0:
        print("key create failed", file=sys.stderr)
        ssh.close()
        return 1

    api_key = ""
    for line in key_out.splitlines():
        if "api_key:" in line:
            api_key = line.split("api_key:", 1)[1].strip()
            break
    if not api_key:
        print("failed to parse api key", file=sys.stderr)
        ssh.close()
        return 1

    # Authenticated call
    code, me_out, _ = run(
        ssh,
        f"curl -sf -H 'Authorization: Bearer {api_key}' http://127.0.0.1:8080/api/v1/auth/me",
    )
    if code != 0:
        print("auth/me failed", file=sys.stderr)
        ssh.close()
        return 1

    # Persistence: restart container, health + auth still OK
    run(ssh, docker(f"cd {REMOTE_DIR}/deploy && docker compose restart"))
    time.sleep(5)
    code, _, _ = run(ssh, "curl -sf http://127.0.0.1:8080/api/v1/health")
    if code != 0:
        print("health after restart failed", file=sys.stderr)
        ssh.close()
        return 1
    code, _, _ = run(
        ssh,
        f"curl -sf -H 'Authorization: Bearer {api_key}' http://127.0.0.1:8080/api/v1/auth/me",
    )
    if code != 0:
        print("auth after restart failed", file=sys.stderr)
        ssh.close()
        return 1

    # Invalid key -> 401
    _, status, _ = run(
        ssh,
        "curl -s -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer ok_invalidkeyinvalidkeyinvalidkey12' "
        "http://127.0.0.1:8080/api/v1/auth/me",
    )
    if status.strip() != "401":
        print(f"expected 401, got {status!r}", file=sys.stderr)
        ssh.close()
        return 1

    # Volume exists
    run(ssh, f"ls -la {REMOTE_DIR}/data/database || ls -la {REMOTE_DIR}/data")

    print("\n=== REMOTE DOCKER ACCEPTANCE PASSED ===")
    print(f"Host: {HOST}")
    print(f"Dir:  {REMOTE_DIR}")
    print("Checks: compose up, SPA /, health, key auth, restart persistence, invalid key 401")
    ssh.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
