#!/usr/bin/env python3
import os
import paramiko

HOST = os.environ.get("OK_REMOTE_HOST", "192.168.10.88")
USER = os.environ.get("OK_REMOTE_USER", "jjq")
PASSWORD = os.environ["OK_REMOTE_PASSWORD"]

ssh = paramiko.SSHClient()
ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
ssh.connect(HOST, username=USER, password=PASSWORD, timeout=30)

cmds = [
    "whoami; uname -a; head -5 /etc/os-release",
    "echo PATH=$PATH",
    "command -v docker || true; command -v docker-compose || true; command -v podman || true",
    "ls -la /usr/bin/docker /usr/local/bin/docker /snap/bin/docker 2>/dev/null || true",
    "groups; id",
    "sudo -n true 2>&1; sudo -n docker version 2>&1 | head -30",
    "systemctl is-active docker 2>&1; systemctl status docker --no-pager 2>&1 | head -20",
    "dpkg -l 2>/dev/null | grep -i docker | head -30 || true",
    "which apt-get yum dnf 2>/dev/null; ls /var/run/docker.sock 2>/dev/null || true",
]

for c in cmds:
    print("====", c)
    _, stdout, stderr = ssh.exec_command(c, timeout=60)
    print(stdout.read().decode("utf-8", errors="replace"))
    err = stderr.read().decode("utf-8", errors="replace")
    if err.strip():
        print("ERR:", err)

ssh.close()
