# OpenKnowledge — GHCR 镜像部署（docker run）

镜像（二选一）：

- Docker Hub：`jjq19920608/openknowledge:latest` / `:v1.0.2`（推荐）
- GHCR：`ghcr.io/jjq1019351137/openknowledge:latest` / `:v1.0.2`

## 目录

```text
deploy/ghcr/
  data/           # 宿主机数据卷（自动创建，勿删）
  run.sh          # Linux/macOS
  run.ps1         # Windows PowerShell
  README.md
```

## 一键启动

**Linux / macOS**

```bash
cd deploy/ghcr
chmod +x run.sh
./run.sh          # 默认 v1.0.2
./run.sh latest   # 或 latest
```

**Windows**

```powershell
cd deploy\ghcr
.\run.ps1
.\run.ps1 latest
```

## 等价 docker run（Docker Hub / v1.0.2）

```bash
mkdir -p "$(pwd)/data"

docker pull jjq19920608/openknowledge:v1.0.2

docker rm -f openknowledge 2>/dev/null || true

docker run -d \
  --name openknowledge \
  --restart unless-stopped \
  -p 8080:8080 \
  -e OK_HOST=0.0.0.0 \
  -e OK_PORT=8080 \
  -e OK_DATA_DIR=/data \
  -e OK_STATIC_DIR=/app/web \
  -e OK_BUSY_TIMEOUT_MS=5000 \
  -e OK_BACKUP_RETAIN=10 \
  -v "$(pwd)/data:/data" \
  jjq19920608/openknowledge:v1.0.2
```

## 首次创建 API Key

```bash
docker exec -it openknowledge openknowledge key create --device "docker" --platform linux
```

请保存打印的 `api_key`（只显示一次）。

## 健康检查

```bash
curl -sf http://127.0.0.1:8080/api/v1/health
```

浏览器打开：`http://<主机IP>:8080/`

## 若 pull 401

1. 仓库 Packages 将 `openknowledge` 设为 **Public**，或  
2. 登录后拉取：

```bash
echo YOUR_GITHUB_TOKEN | docker login ghcr.io -u YOUR_GITHUB_USER --password-stdin
docker pull ghcr.io/jjq1019351137/openknowledge:v1.0.2
```

## 常用命令

```bash
docker logs -f openknowledge
docker restart openknowledge
docker stop openknowledge
```
