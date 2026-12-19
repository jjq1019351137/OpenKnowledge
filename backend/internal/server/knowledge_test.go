package server_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKnowledgeFlow(t *testing.T) {
	srv, key := testServer(t)
	authH := func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	// create tag
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tags", strings.NewReader(`{"name":"Docker"}`))
	authH(req)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("create tag: %d %s", rec.Code, rec.Body.String())
	}
	var tagResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tagResp)
	tagID := tagResp.Data.ID

	// create document
	body := map[string]any{
		"title": "Debian Docker", "type": "markdown",
		"raw_content": "# docker\nrun containers", "normalized_content": "# docker\nrun containers",
		"tag_ids": []string{tagID}, "source_platform": "chatgpt",
	}
	b, _ := json.Marshal(body)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/documents", bytes.NewReader(b))
	authH(req)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("create doc: %d %s", rec.Code, rec.Body.String())
	}
	var docResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &docResp)
	docID := docResp.Data.ID

	// search
	req = httptest.NewRequest(http.MethodPost, "/api/v1/search", strings.NewReader(`{"query":"docker","sort":"relevance"}`))
	authH(req)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("search: %d %s", rec.Code, rec.Body.String())
	}
	var searchResp struct {
		Data struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &searchResp)
	if len(searchResp.Data.Items) == 0 {
		t.Fatal("expected search hits")
	}

	// upload attachment
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "note.txt")
	_, _ = fw.Write([]byte("hello attachment"))
	_ = mw.Close()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+docID+"/attachments", &buf)
	authH(req)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var attResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &attResp)

	// download requires auth
	req = httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+attResp.Data.ID+"/download", nil)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("download without key expected 401, got %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+attResp.Data.ID+"/download", nil)
	authH(req)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("download: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "hello attachment" {
		t.Fatalf("body=%q", rec.Body.String())
	}

	// relation needs second doc
	b2, _ := json.Marshal(map[string]any{"title": "OpenWrt", "type": "plain_text", "raw_content": "router"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/documents", bytes.NewReader(b2))
	authH(req)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	var doc2 struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &doc2)

	relBody, _ := json.Marshal(map[string]string{
		"from_document_id": docID, "to_document_id": doc2.Data.ID, "relation_type": "related",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/relations", bytes.NewReader(relBody))
	authH(req)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("relation: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/documents/"+docID+"/relations", nil)
	authH(req)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("doc relations: %d %s", rec.Code, rec.Body.String())
	}
}
