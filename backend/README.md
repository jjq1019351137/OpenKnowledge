# OpenKnowledge Backend（Phase 1）

Go REST API + SQLite。客户端不得直连数据库。

## 本地运行

```powershell
cd backend
$env:OK_DATA_DIR = "..\data"
$env:OK_HOST = "127.0.0.1"
$env:OK_PORT = "8080"

go run ./cmd/openknowledge migrate
go run ./cmd/openknowledge key create --device "Windows-PC" --platform windows
go run ./cmd/openknowledge serve
```

健康检查（无需 Key）：

```text
GET http://127.0.0.1:8080/api/v1/health
```

受保护接口：

```text
Authorization: Bearer <api_key>
```

## CLI

```text
openknowledge key create|list|revoke|rotate
openknowledge backup create|list|verify
openknowledge migrate
openknowledge version
```

## 测试

```powershell
go test ./...
```

## Docker

```powershell
cd deploy
docker compose up --build -d
docker exec -it openknowledge openknowledge key create --device "docker" --platform linux
```

默认端口绑定 `127.0.0.1:8080`。
