package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/openknowledge/openknowledge/desktop/internal/config"
	"github.com/openknowledge/openknowledge/desktop/internal/contentdetect"
	"github.com/openknowledge/openknowledge/desktop/internal/platform"
	"github.com/openknowledge/openknowledge/desktop/internal/tray"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx      context.Context
	cfg      config.Config
	platform platform.Services
	client   *http.Client

	mu       sync.Mutex
	ballMode bool
	peeked   bool
	edgeStop chan struct{}
	savedX   int
	savedY   int
	savedW   int
	savedH   int
}

func NewApp() *App {
	cfg, _ := config.Load()
	return &App{
		cfg:      cfg,
		platform: platform.New(),
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	_ = a.platform.RegisterHotkeys(platform.HotkeyHandlers{
		OnShowSearch:    a.ShowQuickSearch,
		OnSaveClipboard: func() { _, _ = a.SaveClipboard() },
	})
	tray.Start(tray.Actions{
		ShowMain:      a.ShowMainWindow,
		ShowSearch:    a.ShowQuickSearch,
		SaveClipboard: func() { _, _ = a.SaveClipboard() },
		Quit: func() {
			if a.ctx != nil {
				runtime.Quit(a.ctx)
			}
		},
	})
	_ = a.ApplyLayoutMode(a.cfg.LayoutMode)
	a.ApplyAppearance()
}

func (a *App) shutdown(ctx context.Context) {
	a.stopEdgeWatch()
	a.platform.UnregisterHotkeys()
	a.platform.StopTray()
	tray.Stop()
}

func (a *App) GetCapabilities() platform.Capabilities {
	return a.platform.Capabilities()
}

func (a *App) GetConfig() config.Config {
	return a.cfg
}

func (a *App) SaveConfig(cfg config.Config) error {
	config.Normalize(&cfg)
	a.cfg = cfg
	if err := config.Save(cfg); err != nil {
		return err
	}
	a.ApplyAppearance()
	return nil
}

// ApplyAppearance applies glass / opacity to the native window + notifies UI.
func (a *App) ApplyAppearance() {
	if a.ctx == nil {
		return
	}
	a.mu.Lock()
	ball := a.ballMode
	a.mu.Unlock()
	if ball {
		// Ball keeps its own solid tint; don't overwrite while floating.
		return
	}
	op := a.cfg.Opacity
	if op < 30 {
		op = 30
	}
	if op > 100 {
		op = 100
	}
	alpha := uint8(255)
	if a.cfg.GlassEnabled {
		alpha = uint8(op * 255 / 100)
	}
	r, g, b := themeRGB(a.cfg.UITheme)
	runtime.WindowSetBackgroundColour(a.ctx, r, g, b, alpha)
	runtime.WindowSetAlwaysOnTop(a.ctx, a.cfg.AlwaysOnTop)
	runtime.EventsEmit(a.ctx, "appearance", map[string]any{
		"glass_enabled": a.cfg.GlassEnabled,
		"glass_blur":    a.cfg.GlassBlur,
		"opacity":       op,
		"ui_theme":      a.cfg.UITheme,
		"always_on_top": a.cfg.AlwaysOnTop,
	})
}

func (a *App) IsAlwaysOnTop() bool {
	return a.cfg.AlwaysOnTop
}

func (a *App) SetAlwaysOnTop(on bool) error {
	a.cfg.AlwaysOnTop = on
	_ = config.Save(a.cfg)
	if a.ctx != nil {
		runtime.WindowSetAlwaysOnTop(a.ctx, on)
		runtime.EventsEmit(a.ctx, "always-on-top", on)
	}
	return nil
}

func (a *App) ToggleAlwaysOnTop() (bool, error) {
	on := !a.cfg.AlwaysOnTop
	if err := a.SetAlwaysOnTop(on); err != nil {
		return a.cfg.AlwaysOnTop, err
	}
	return on, nil
}

func themeRGB(theme string) (uint8, uint8, uint8) {
	switch theme {
	case "black":
		return 32, 36, 40
	case "orange":
		return 255, 244, 230
	case "pink":
		return 255, 240, 245
	case "white":
		return 255, 255, 255
	default: // system → light default; CSS prefers-color-scheme handles dark
		return 245, 248, 252
	}
}

func (a *App) GetLayoutMode() string {
	if a.cfg.LayoutMode == "portrait" {
		return "portrait"
	}
	return "landscape"
}

func (a *App) ApplyLayoutMode(mode string) error {
	if a.ctx == nil {
		a.cfg.LayoutMode = mode
		return config.Save(a.cfg)
	}
	a.mu.Lock()
	if a.ballMode {
		a.mu.Unlock()
		return fmt.Errorf("请先退出悬浮窗模式")
	}
	a.mu.Unlock()

	if mode != "portrait" {
		mode = "landscape"
	}
	a.cfg.LayoutMode = mode
	_ = config.Save(a.cfg)

	// Keep user pin preference across layout changes; clear max so edges stay free-resize.
	runtime.WindowSetAlwaysOnTop(a.ctx, a.cfg.AlwaysOnTop)
	runtime.WindowSetMaxSize(a.ctx, 0, 0)
	if mode == "portrait" {
		runtime.WindowSetMinSize(a.ctx, 360, 400)
		runtime.WindowSetSize(a.ctx, 400, 600)
	} else {
		runtime.WindowSetMinSize(a.ctx, 360, 400)
		runtime.WindowSetSize(a.ctx, 800, 600)
	}
	runtime.WindowShow(a.ctx)
	runtime.EventsEmit(a.ctx, "layout-mode", mode)
	return nil
}

func (a *App) IsBallMode() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ballMode
}

func (a *App) EnterBallMode() error {
	if a.ctx == nil {
		return fmt.Errorf("app not ready")
	}
	a.mu.Lock()
	if a.ballMode {
		a.mu.Unlock()
		return nil
	}
	a.savedW, a.savedH = runtime.WindowGetSize(a.ctx)
	a.savedX, a.savedY = runtime.WindowGetPosition(a.ctx)
	a.ballMode = true
	a.peeked = false
	a.mu.Unlock()

	const ball = 64
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	// Transparent chrome; CSS draws a square tile (not a sphere).
	runtime.WindowSetBackgroundColour(a.ctx, 0, 0, 0, 0)
	runtime.WindowSetMaxSize(a.ctx, ball, ball)
	runtime.WindowSetMinSize(a.ctx, ball, ball)
	runtime.WindowSetSize(a.ctx, ball, ball)

	// Park inset from edges so edge-peek does not fire immediately.
	if screens, err := runtime.ScreenGetAll(a.ctx); err == nil && len(screens) > 0 {
		scr := screens[0]
		for _, s := range screens {
			if s.IsCurrent || s.IsPrimary {
				scr = s
				break
			}
		}
		sw, sh := scr.Size.Width, scr.Size.Height
		if sw <= 0 {
			sw = scr.Width
		}
		if sh <= 0 {
			sh = scr.Height
		}
		runtime.WindowSetPosition(a.ctx, clamp(sw-ball-80, 0, sw-ball), clamp(sh-ball-100, 0, sh-ball))
	}

	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
	runtime.EventsEmit(a.ctx, "ball-mode", true)
	a.startEdgeWatch()
	return nil
}

func (a *App) ExitBallMode() error {
	if a.ctx == nil {
		return fmt.Errorf("app not ready")
	}
	a.stopEdgeWatch()
	a.mu.Lock()
	a.ballMode = false
	a.peeked = false
	sx, sy, sw, sh := a.savedX, a.savedY, a.savedW, a.savedH
	a.mu.Unlock()

	runtime.WindowSetAlwaysOnTop(a.ctx, a.cfg.AlwaysOnTop)
	// Clear ball size lock so free border resize works again.
	runtime.WindowSetMaxSize(a.ctx, 0, 0)
	runtime.WindowSetMinSize(a.ctx, 360, 400)
	_ = a.ApplyLayoutMode(a.cfg.LayoutMode)
	a.ApplyAppearance()
	if sw > 0 && sh > 0 {
		runtime.WindowSetPosition(a.ctx, sx, sy)
	}
	runtime.EventsEmit(a.ctx, "ball-mode", false)
	return nil
}

func (a *App) ToggleBallMode() error {
	a.mu.Lock()
	on := a.ballMode
	a.mu.Unlock()
	if on {
		return a.ExitBallMode()
	}
	return a.EnterBallMode()
}

func (a *App) startEdgeWatch() {
	a.stopEdgeWatch()
	a.edgeStop = make(chan struct{})
	stop := a.edgeStop
	go func() {
		t := time.NewTicker(180 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.edgeTick()
			}
		}
	}()
}

func (a *App) stopEdgeWatch() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.edgeStop != nil {
		close(a.edgeStop)
		a.edgeStop = nil
	}
}

func (a *App) edgeTick() {
	a.mu.Lock()
	if !a.ballMode || a.ctx == nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	x, y := runtime.WindowGetPosition(a.ctx)
	w, h := runtime.WindowGetSize(a.ctx)
	screens, err := runtime.ScreenGetAll(a.ctx)
	if err != nil || len(screens) == 0 {
		return
	}
	scr := screens[0]
	for _, s := range screens {
		if s.IsCurrent || s.IsPrimary {
			scr = s
			break
		}
	}
	sw, sh := scr.Size.Width, scr.Size.Height
	if sw <= 0 {
		sw = scr.Width
	}
	if sh <= 0 {
		sh = scr.Height
	}
	const edge = 4
	const peek = 12
	const ball = 64
	left := x <= edge
	right := x+w >= sw-edge
	top := y <= edge
	bottom := y+h >= sh-edge

	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.ballMode {
		return
	}
	// Already peeked: stay until ExpandBall / ExitBallMode (avoid fighting drag).
	if a.peeked {
		return
	}
	// Only snap when clearly stuck on an edge (not while free-dragging nearby).
	if left || right || top || bottom {
		a.peeked = true
		nx, ny, nw, nh := x, y, peek, ball
		if left {
			nx, ny, nw, nh = 0, clamp(y, 0, sh-ball), peek, ball
		} else if right {
			nx, ny, nw, nh = sw-peek, clamp(y, 0, sh-ball), peek, ball
		} else if top {
			nx, ny, nw, nh = clamp(x, 0, sw-ball), 0, ball, peek
		} else if bottom {
			nx, ny, nw, nh = clamp(x, 0, sw-ball), sh-peek, ball, peek
		}
		runtime.WindowSetMaxSize(a.ctx, nw, nh)
		runtime.WindowSetMinSize(a.ctx, nw, nh)
		runtime.WindowSetSize(a.ctx, nw, nh)
		runtime.WindowSetPosition(a.ctx, nx, ny)
		runtime.EventsEmit(a.ctx, "ball-peek", true)
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *App) ExpandBall() {
	a.mu.Lock()
	if !a.ballMode {
		a.mu.Unlock()
		return
	}
	a.peeked = false
	a.mu.Unlock()
	if a.ctx == nil {
		return
	}
	const ball = 64
	runtime.WindowSetMaxSize(a.ctx, ball, ball)
	runtime.WindowSetMinSize(a.ctx, ball, ball)
	runtime.WindowSetSize(a.ctx, ball, ball)
	x, y := runtime.WindowGetPosition(a.ctx)
	runtime.WindowSetPosition(a.ctx, clamp(x, 24, 4000), clamp(y, 24, 4000))
	runtime.WindowShow(a.ctx)
	runtime.EventsEmit(a.ctx, "ball-peek", false)
}

func (a *App) ShowMainWindow() {
	if a.ctx == nil {
		return
	}
	a.mu.Lock()
	ball := a.ballMode
	a.mu.Unlock()
	if ball {
		_ = a.ExitBallMode()
		return
	}
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
	runtime.EventsEmit(a.ctx, "navigate", "/")
}

func (a *App) ShowQuickSearch() {
	if a.ctx == nil {
		return
	}
	_ = a.ExitBallMode()
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
	runtime.EventsEmit(a.ctx, "navigate", "/search")
	runtime.EventsEmit(a.ctx, "quick-search", true)
}

func (a *App) HideWindow() {
	if a.ctx == nil {
		return
	}
	runtime.WindowHide(a.ctx)
}

func (a *App) ReadClipboard() (string, error) {
	return a.platform.ReadClipboardText()
}

type saveResult struct {
	OK         bool   `json:"ok"`
	DocumentID string `json:"document_id,omitempty"`
	Message    string `json:"message"`
	Created    bool   `json:"created,omitempty"`
}

func (a *App) SaveClipboard() (saveResult, error) {
	text, err := a.platform.ReadClipboardText()
	if err != nil {
		return saveResult{Message: err.Error()}, err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return saveResult{OK: false, Message: "剪贴板为空"}, nil
	}
	title := text
	if len([]rune(title)) > 40 {
		title = string([]rune(title)[:40]) + "…"
	}
	return a.UpsertDocument(title, text, 0, 0)
}

// CreateOrMark upserts by title; markTarget: title|content|both; markLevel 1..3.
func (a *App) CreateOrMark(title, content, markTarget string, markLevel int) (saveResult, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return saveResult{OK: false, Message: "标题不能为空（标题即唯一 ID）"}, nil
	}
	tm, cm := 0, 0
	switch markTarget {
	case "content":
		cm = markLevel
	case "both":
		tm, cm = markLevel, markLevel
	default:
		tm = markLevel
	}
	if content == "" {
		content = title
	}
	return a.UpsertDocument(title, content, tm, cm)
}

// CreateNewTitle creates a brand-new document by unique title (fails if title exists).
func (a *App) CreateNewTitle(title, content string) (saveResult, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return saveResult{OK: false, Message: "请输入新标题（唯一 ID）"}, nil
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return saveResult{OK: false, Message: "未配置 API Key"}, fmt.Errorf("未配置 API Key")
	}
	body := map[string]any{
		"title":              title,
		"type":               "text",
		"raw_content":        content,
		"normalized_content": content,
		"source_platform":    "desktop",
	}
	base := strings.TrimRight(a.cfg.ServerURL, "/")
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, base+"/api/v1/documents", bytes.NewReader(b))
	if err != nil {
		return saveResult{OK: false, Message: err.Error()}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return saveResult{OK: false, Message: err.Error()}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusConflict {
		return saveResult{OK: false, Message: "标题已存在，请换一个唯一标题"}, nil
	}
	if resp.StatusCode >= 300 {
		return saveResult{OK: false, Message: fmt.Sprintf("API %d: %s", resp.StatusCode, string(raw))}, fmt.Errorf("API %d", resp.StatusCode)
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			ID string `json:"id"`
		} `json:"data"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return saveResult{OK: false, Message: err.Error()}, err
	}
	if !env.Success {
		msg := "创建失败"
		if env.Error != nil && env.Error.Message != "" {
			msg = env.Error.Message
		}
		return saveResult{OK: false, Message: msg}, fmt.Errorf("%s", msg)
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "clipboard-saved", env.Data.ID)
	}
	return saveResult{OK: true, DocumentID: env.Data.ID, Message: "已新建标题", Created: true}, nil
}

// DeleteDocumentByTitle removes the document with the given unique title.
func (a *App) DeleteDocumentByTitle(title string) (saveResult, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return saveResult{OK: false, Message: "标题不能为空"}, nil
	}
	doc, err := a.GetDocumentByTitle(title)
	if err != nil {
		return saveResult{OK: false, Message: err.Error()}, err
	}
	if strings.TrimSpace(doc.ID) == "" {
		return saveResult{OK: false, Message: "未找到标题：" + title}, nil
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return saveResult{OK: false, Message: "未配置 API Key"}, fmt.Errorf("未配置 API Key")
	}
	base := strings.TrimRight(a.cfg.ServerURL, "/")
	req, err := http.NewRequest(http.MethodDelete, base+"/api/v1/documents/"+url.PathEscape(doc.ID), nil)
	if err != nil {
		return saveResult{OK: false, Message: err.Error()}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	resp, err := a.client.Do(req)
	if err != nil {
		return saveResult{OK: false, Message: err.Error()}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusNotFound {
		return saveResult{OK: false, Message: "文档不存在或已删除"}, nil
	}
	if resp.StatusCode >= 300 {
		return saveResult{OK: false, Message: fmt.Sprintf("API %d: %s", resp.StatusCode, string(raw))}, fmt.Errorf("API %d", resp.StatusCode)
	}
	return saveResult{OK: true, DocumentID: doc.ID, Message: "已删除：" + title}, nil
}

func (a *App) UpsertDocument(title, content string, titleMark, contentMark int) (saveResult, error) {
	return a.UpsertDocumentTyped(title, content, "mixed", titleMark, contentMark)
}

func (a *App) UpsertDocumentTyped(title, content, docType string, titleMark, contentMark int) (saveResult, error) {
	if strings.TrimSpace(docType) == "" {
		docType = "mixed"
	}
	body := map[string]any{
		"title":              title,
		"type":               docType,
		"raw_content":        content,
		"normalized_content": content,
		"source_platform":    "desktop",
		"title_mark":         titleMark,
		"content_mark":       contentMark,
	}
	id, created, err := a.upsertDocument(body)
	if err != nil {
		return saveResult{OK: false, Message: err.Error()}, err
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "clipboard-saved", id)
	}
	msg := "已更新"
	if created {
		msg = "已新建"
	}
	return saveResult{OK: true, DocumentID: id, Message: msg, Created: created}, nil
}

func (a *App) upsertDocument(payload map[string]any) (string, bool, error) {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return "", false, fmt.Errorf("未配置 API Key，请先在设置中填写")
	}
	base := strings.TrimRight(a.cfg.ServerURL, "/")
	b, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, base+"/api/v1/documents/upsert", bytes.NewReader(b))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", false, fmt.Errorf("API %d: %s", resp.StatusCode, string(raw))
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			ID string `json:"id"`
		} `json:"data"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", false, err
	}
	if !env.Success {
		msg := "upsert failed"
		if env.Error != nil {
			msg = env.Error.Message
		}
		return "", false, fmt.Errorf("%s", msg)
	}
	return env.Data.ID, resp.StatusCode == http.StatusCreated, nil
}

func (a *App) createDocument(payload map[string]any) (string, error) {
	id, _, err := a.upsertDocument(payload)
	return id, err
}

func (a *App) TestConnection() (string, error) {
	base := strings.TrimRight(a.cfg.ServerURL, "/")
	req, err := http.NewRequest(http.MethodGet, base+"/api/v1/auth/me", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, string(raw))
	}
	return string(raw), nil
}

type searchHit struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Type    string `json:"type"`
	Snippet string `json:"snippet,omitempty"`
}

type docView struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Type    string `json:"type"`
	Content string `json:"content"`
}

func (a *App) GetDocument(id string) (docView, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return docView{}, fmt.Errorf("id required")
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return docView{}, fmt.Errorf("未配置 API Key")
	}
	base := strings.TrimRight(a.cfg.ServerURL, "/")
	req, err := http.NewRequest(http.MethodGet, base+"/api/v1/documents/"+url.PathEscape(id), nil)
	if err != nil {
		return docView{}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	resp, err := a.client.Do(req)
	if err != nil {
		return docView{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return docView{}, fmt.Errorf("API %d: %s", resp.StatusCode, string(raw))
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			ID                string `json:"id"`
			Title             string `json:"title"`
			Type              string `json:"type"`
			RawContent        string `json:"raw_content"`
			NormalizedContent string `json:"normalized_content"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return docView{}, err
	}
	// Prefer raw so edit/reload keeps exact spacing (no norm-side rewrite).
	content := env.Data.RawContent
	if content == "" {
		content = env.Data.NormalizedContent
	}
	return docView{
		ID:      env.Data.ID,
		Title:   env.Data.Title,
		Type:    env.Data.Type,
		Content: content,
	}, nil
}

// SearchDocuments scope: title（仅标题）| hybrid（本地向量混合）| full（全文 FTS）。
func (a *App) SearchDocuments(query string, scope string) ([]searchHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []searchHit{}, nil
	}
	scope = strings.ToLower(strings.TrimSpace(scope))
	switch scope {
	case "title", "hybrid", "full":
	default:
		scope = "title"
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return nil, fmt.Errorf("未配置 API Key")
	}
	base := strings.TrimRight(a.cfg.ServerURL, "/")
	payload, _ := json.Marshal(map[string]any{"query": query, "scope": scope, "sort": "relevance"})
	req, err := http.NewRequest(http.MethodPost, base+"/api/v1/search", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API %d: %s", resp.StatusCode, string(raw))
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Items []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				Type  string `json:"type"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	out := make([]searchHit, 0, len(env.Data.Items))
	for _, it := range env.Data.Items {
		out = append(out, searchHit{ID: it.ID, Title: it.Title, Type: it.Type})
	}
	return out, nil
}

// GetDocumentByTitle loads a document by exact title (for edit-page refresh).
func (a *App) GetDocumentByTitle(title string) (docView, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return docView{}, fmt.Errorf("标题不能为空")
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return docView{}, fmt.Errorf("未配置 API Key")
	}
	base := strings.TrimRight(a.cfg.ServerURL, "/")
	req, err := http.NewRequest(http.MethodGet, base+"/api/v1/documents/by-title?title="+url.QueryEscape(title), nil)
	if err != nil {
		return docView{}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	resp, err := a.client.Do(req)
	if err != nil {
		return docView{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusNotFound {
		return docView{}, fmt.Errorf("未找到标题：%s", title)
	}
	if resp.StatusCode >= 300 {
		return docView{}, fmt.Errorf("API %d: %s", resp.StatusCode, string(raw))
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			ID                string `json:"id"`
			Title             string `json:"title"`
			Type              string `json:"type"`
			RawContent        string `json:"raw_content"`
			NormalizedContent string `json:"normalized_content"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return docView{}, err
	}
	// Prefer raw so edit/reload keeps exact spacing.
	content := env.Data.RawContent
	if content == "" {
		content = env.Data.NormalizedContent
	}
	t := env.Data.Title
	if t == "" {
		t = title
	}
	return docView{
		ID:      env.Data.ID,
		Title:   t,
		Type:    env.Data.Type,
		Content: content,
	}, nil
}

func (a *App) getDocumentByTitle(title string) (content string, docType string, err error) {
	doc, err := a.GetDocumentByTitle(title)
	if err != nil {
		if strings.Contains(err.Error(), "未找到标题") {
			return "", "", nil
		}
		return "", "", err
	}
	return doc.Content, doc.Type, nil
}

// ImportContent kind=text|code|auto；reverse=true 时新内容置顶并用分割线隔开。
// auto：识别 GPT 混排（说明文字 + 命令/代码），只给代码段加围栏，阅读页可一键复制。
func (a *App) ImportContent(title, content, kind string, reverse bool) (saveResult, error) {
	title = strings.TrimSpace(title)
	content = strings.TrimSpace(content)
	if title == "" {
		return saveResult{OK: false, Message: "标题不能为空"}, nil
	}
	if content == "" {
		return saveResult{OK: false, Message: "内容不能为空"}, nil
	}
	norm := contentdetect.Normalize(content, kind)
	block := norm.Text
	kind = norm.Kind
	existing, existingType, err := a.getDocumentByTitle(title)
	if err != nil {
		return saveResult{OK: false, Message: err.Error()}, err
	}
	docType := existingType
	if docType == "" {
		if kind == "code" {
			docType = "code"
		} else {
			docType = "mixed"
		}
	} else if kind == "code" && (docType == "plain_text" || docType == "text") {
		docType = "mixed"
	} else if kind == "text" && docType == "code" && strings.Contains(block, "```") {
		docType = "mixed"
	}
	// Local wall-clock so formatTs matches user expectation (not UTC Z).
	ts := time.Now().Format("2006-01-02T15:04:05")
	hr := "<!--ok:hr style=solid ts=" + ts + "-->"
	merged := block
	if strings.TrimSpace(existing) != "" {
		if reverse {
			merged = block + "\n\n" + hr + "\n\n" + existing
		} else {
			merged = existing + "\n\n" + hr + "\n\n" + block
		}
	}
	return a.UpsertDocumentTyped(title, merged, docType, 0, 0)
}

// ListRecentTitles returns up to limit document titles ordered by updated_at desc.
func (a *App) ListRecentTitles(limit int) ([]string, error) {
	if limit < 1 {
		limit = 15
	}
	if limit > 30 {
		limit = 30
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return nil, fmt.Errorf("未配置 API Key")
	}
	base := strings.TrimRight(a.cfg.ServerURL, "/")
	u := fmt.Sprintf("%s/api/v1/documents?page=1&page_size=%d&sort=updated_at&order=desc", base, limit)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API %d: %s", resp.StatusCode, string(raw))
	}
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Items []struct {
				Title string `json:"title"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(env.Data.Items))
	seen := map[string]struct{}{}
	for _, it := range env.Data.Items {
		t := strings.TrimSpace(it.Title)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out, nil
}
