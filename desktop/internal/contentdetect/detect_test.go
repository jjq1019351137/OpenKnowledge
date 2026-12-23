package contentdetect

import (
	"strings"
	"testing"
)

func TestNormalize_GPTMixed(t *testing.T) {
	in := `可以按下面步骤操作：

1. 先进入目录
cd /data
ls -la

2. 再启动服务
docker compose up -d

完成后打开浏览器即可。`
	r := Normalize(in, "auto")
	if r.Kind != "text" {
		t.Fatalf("kind=%s want text", r.Kind)
	}
	if !strings.Contains(r.Text, "```") {
		t.Fatalf("expected fenced code, got:\n%s", r.Text)
	}
	if !strings.Contains(r.Text, "完成后打开浏览器") {
		t.Fatalf("prose lost:\n%s", r.Text)
	}
	// Should not wrap entire reply as one fence
	if strings.HasPrefix(strings.TrimSpace(r.Text), "```") && strings.Count(r.Text, "```") == 2 {
		t.Fatalf("wrapped whole reply:\n%s", r.Text)
	}
}

func TestNormalize_ExistingFences(t *testing.T) {
	in := "说明如下：\n\n```go\nfunc main() {}\n```\n\n结束。"
	r := Normalize(in, "auto")
	if r.Text != in {
		t.Fatalf("should keep existing fences unchanged")
	}
	if r.Kind != "text" {
		t.Fatalf("kind=%s", r.Kind)
	}
}

func TestNormalize_PureCode(t *testing.T) {
	in := "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}"
	r := Normalize(in, "auto")
	if r.Kind != "code" {
		t.Fatalf("kind=%s want code", r.Kind)
	}
	if !strings.Contains(r.Text, "```") {
		t.Fatalf("expected fence")
	}
}

func TestNormalize_ForceText(t *testing.T) {
	in := "func main() {}"
	r := Normalize(in, "text")
	if r.Text != in || r.Kind != "text" {
		t.Fatalf("force text failed: %+v", r)
	}
}

func TestNormalize_DockerAndToken(t *testing.T) {
	in := `部署说明如下

docker pull example/app:latest

docker run -d \
  --name demo \
  -p 8080:80 \
  -v /vol1/data:/data \
  example/app:latest

API 密钥
` + "cdb747053d63ac22e0b99aa5df794636abcd" + `

读访问令牌
` + "eyJhbGciOiJIUzI1NiJ9.eyJhdWQiOiJ0ZXN0In0.signatureplaceholderxx"

	r := Normalize(in, "auto")
	if !strings.Contains(r.Text, "```") {
		t.Fatalf("expected fences:\n%s", r.Text)
	}
	if !strings.Contains(r.Text, "docker pull") {
		t.Fatalf("docker lost:\n%s", r.Text)
	}
	// token lines should be inside fences for one-click copy
	if strings.Count(r.Text, "```") < 4 {
		t.Fatalf("expected multiple code boxes, got:\n%s", r.Text)
	}
}

func TestLooksLikeSecretLine(t *testing.T) {
	cases := []string{
		"dckr_pat_bTRDgy7n3XaoA9Uq3FUBDy-PNVwxxxx",
		"eyJhbGciOiJIUzI1NiJ9.eyJhdWQiOiJjZGI3In0.abc",
		"AT_d7ozTun7rqzEvALVHZNayttbo69DDOdzxx",
	}
	for _, c := range cases {
		if !looksLikeSecretLine(c) {
			t.Fatalf("should detect secret: %s", c[:20])
		}
	}
}
