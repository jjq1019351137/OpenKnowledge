#!/usr/bin/env python3
import os
import sys

import paramiko

HOST = os.environ.get("OK_REMOTE_HOST", "192.168.10.88")
USER = os.environ.get("OK_REMOTE_USER", "jjq")
PASSWORD = os.environ.get("OK_REMOTE_PASSWORD", "")
DEVICE = os.environ.get("OK_DEVICE", "web")
PLATFORM = os.environ.get("OK_PLATFORM", "web")

ssh = paramiko.SSHClient()
ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
ssh.connect(HOST, username=USER, password=PASSWORD, timeout=30)
cmd = (
    "sg docker -c "
    f"'docker exec openknowledge openknowledge key create --device {DEVICE} --platform {PLATFORM}'"
)
_, stdout, stderr = ssh.exec_command(cmd, timeout=60)
out = stdout.read().decode()
err = stderr.read().decode()
sys.stdout.write(out)
if err.strip():
    sys.stderr.write(err)
ssh.close()
sys.exit(0 if "api_key:" in out else 1)
