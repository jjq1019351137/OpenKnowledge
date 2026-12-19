#!/usr/bin/env python3
"""Install Docker Engine on remote Debian host (uses sudo password)."""

import os
import sys
import time

import paramiko

HOST = os.environ.get("OK_REMOTE_HOST", "192.168.10.88")
USER = os.environ.get("OK_REMOTE_USER", "jjq")
PASSWORD = os.environ["OK_REMOTE_PASSWORD"]


def run(ssh, cmd, timeout=1200):
    print("$", cmd)
    # Feed sudo password via stdin when needed
    full = f"echo {PASSWORD!r} | sudo -S -p '' bash -lc {cmd!r}"
    # safer: use printf and escape carefully
    full = "sudo -S -p '' bash -lc " + repr(cmd)
    stdin, stdout, stderr = ssh.exec_command(full, timeout=timeout)
    stdin.write(PASSWORD + "\n")
    stdin.flush()
    out = stdout.read().decode("utf-8", errors="replace")
    err = stderr.read().decode("utf-8", errors="replace")
    code = stdout.channel.recv_exit_status()
    if out.strip():
        print(out[-4000:])
    # filter password prompts noise
    err_lines = [ln for ln in err.splitlines() if "password" not in ln.lower()]
    if err_lines:
        print("\n".join(err_lines[-80:]), file=sys.stderr)
    return code, out, err


def main():
    ssh = paramiko.SSHClient()
    ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    ssh.connect(HOST, username=USER, password=PASSWORD, timeout=30)

    cmds = [
        "export DEBIAN_FRONTEND=noninteractive; apt-get update -y",
        "export DEBIAN_FRONTEND=noninteractive; apt-get install -y docker.io docker-compose-v2 curl ca-certificates",
        "systemctl enable --now docker",
        "usermod -aG docker jjq || true",
        "docker --version",
        "docker compose version || docker-compose --version || true",
        "systemctl is-active docker",
    ]
    for c in cmds:
        code, _, _ = run(ssh, c)
        if code != 0 and "usermod" not in c:
            # compose plugin package name may differ
            if "docker-compose-v2" in c:
                print("retry with docker-compose package...")
                code2, _, _ = run(
                    ssh,
                    "export DEBIAN_FRONTEND=noninteractive; apt-get install -y docker.io docker-compose curl ca-certificates",
                )
                if code2 != 0:
                    ssh.close()
                    return 1
                continue
            print("FAILED:", c, file=sys.stderr)
            ssh.close()
            return 1
        time.sleep(1)

    # newgrp not persistent; verify with sg docker
    code, out, _ = run(ssh, "sg docker -c 'docker info' | head -20")
    ssh.close()
    if code != 0:
        print("docker info via sg failed; may need re-login, will try sudo docker in accept script", file=sys.stderr)
    print("DOCKER INSTALL DONE")
    return 0


if __name__ == "__main__":
    sys.exit(main())
