#!/usr/bin/env python3
"""Update remote compose port bind to LAN and recreate container. No local Docker."""

from __future__ import annotations

import os
import sys
import time

import paramiko

HOST = os.environ.get("OK_REMOTE_HOST", "192.168.10.88")
USER = os.environ.get("OK_REMOTE_USER", "jjq")
PASSWORD = os.environ.get("OK_REMOTE_PASSWORD", "")
REMOTE_DIR = os.environ.get("OK_REMOTE_DIR", "/home/jjq/OpenKnowledge")
COMPOSE = f"{REMOTE_DIR}/deploy/docker-compose.yml"


def run(ssh: paramiko.SSHClient, cmd: str, timeout: int = 300) -> tuple[int, str, str]:
    print(f"$ {cmd}")
    _, stdout, stderr = ssh.exec_command(cmd, timeout=timeout)
    out = stdout.read().decode("utf-8", errors="replace")
    err = stderr.read().decode("utf-8", errors="replace")
    code = stdout.channel.recv_exit_status()
    if out.strip():
        print(out)
    if err.strip():
        print(err, file=sys.stderr)
    return code, out, err


def docker(cmd: str) -> str:
    escaped = cmd.replace("'", "'\"'\"'")
    return f"sg docker -c '{escaped}'"


def main() -> int:
    if not PASSWORD:
        print("OK_REMOTE_PASSWORD required", file=sys.stderr)
        return 2

    ssh = paramiko.SSHClient()
    ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    ssh.connect(HOST, username=USER, password=PASSWORD, timeout=30)

    # Patch compose ports on remote (keep running image; no rebuild needed)
    code, _, _ = run(
        ssh,
        f"sed -i 's/\"127.0.0.1:8080:8080\"/\"8080:8080\"/' {COMPOSE} && "
        f"grep -A1 ports {COMPOSE}",
    )
    if code != 0:
        ssh.close()
        return 1

    code, _, _ = run(
        ssh,
        docker(f"cd {REMOTE_DIR}/deploy && docker compose up -d --force-recreate"),
        timeout=300,
    )
    if code != 0:
        ssh.close()
        return 1

    time.sleep(3)
    run(ssh, docker('docker ps --format "{{.Names}} {{.Ports}}"'))
    run(ssh, "ss -lntp | grep 8080 || true")

    # Verify from remote via LAN IP
    code, out, _ = run(ssh, "curl -sf http://192.168.10.88:8080/api/v1/health")
    if code != 0 or '"status"' not in out:
        print("LAN health failed", file=sys.stderr)
        ssh.close()
        return 1

    _, root, _ = run(ssh, "curl -s -o /dev/null -w '%{http_code}' http://192.168.10.88:8080/")
    print(f"\nLAN /api/v1/health OK; GET / returns HTTP {root.strip()} (API-only, expected 404)")
    print("Use: http://192.168.10.88:8080/api/v1/health")
    ssh.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
