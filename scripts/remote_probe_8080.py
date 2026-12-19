#!/usr/bin/env python3
import os
import paramiko

HOST = os.environ.get("OK_REMOTE_HOST", "192.168.10.88")
USER = os.environ.get("OK_REMOTE_USER", "jjq")
PASSWORD = os.environ.get("OK_REMOTE_PASSWORD", "")

ssh = paramiko.SSHClient()
ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
ssh.connect(HOST, username=USER, password=PASSWORD, timeout=30)

cmds = [
    'sg docker -c "docker ps --format \'{{.Names}} {{.Ports}}\'"',
    "ss -lntp | grep 8080 || true",
    "curl -s -o /dev/null -w 'root=%{http_code}\\n' http://127.0.0.1:8080/",
    "curl -s -o /dev/null -w 'health=%{http_code}\\n' http://127.0.0.1:8080/api/v1/health",
    "curl -s -o /dev/null -w 'lan_root=%{http_code}\\n' http://192.168.10.88:8080/ || echo lan_root=fail",
    "curl -s -o /dev/null -w 'lan_health=%{http_code}\\n' http://192.168.10.88:8080/api/v1/health || echo lan_health=fail",
    "grep -n ports -A2 /home/jjq/OpenKnowledge/deploy/docker-compose.yml",
]
for c in cmds:
    print(f"$ {c}")
    _, o, e = ssh.exec_command(c, timeout=30)
    print(o.read().decode() + e.read().decode())
ssh.close()
