// Package contentdetect normalizes pasted GPT answers (prose + code) into
// markdown with fenced code blocks so the read view can show copy buttons.
package contentdetect

import (
	"strings"
	"unicode"
)

// Result is the normalized paste ready to store.
type Result struct {
	Text string // may contain ``` fences around code islands
	Kind string // text | code  (text = mixed/markdown; code = pure code block)
}

// Normalize prepares content for import.
// kind: auto|text|code — text/code skip auto-detection of islands but still
// respect explicit fences; auto fences unfenced code islands in GPT replies.
func Normalize(content, kind string) Result {
	content = strings.TrimRight(content, "\n")
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "auto"
	}

	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return Result{Text: content, Kind: "text"}
	}

	if kind == "code" {
		if hasFence(trimmed) {
			return Result{Text: content, Kind: "text"} // already markdown fences
		}
		return Result{Text: wrapFence(content, guessLang(content)), Kind: "code"}
	}
	if kind == "text" {
		return Result{Text: content, Kind: "text"}
	}

	// auto
	if hasFence(trimmed) {
		// Keep GPT markdown as-is; do not wrap the whole reply.
		return Result{Text: content, Kind: "text"}
	}

	normalized, hadProse, hadCode := fenceCodeIslands(content)
	if hadCode && !hadProse {
		return Result{Text: normalized, Kind: "code"}
	}
	if hadCode {
		return Result{Text: normalized, Kind: "text"}
	}
	if LooksLikeCode(content) {
		return Result{Text: wrapFence(content, guessLang(content)), Kind: "code"}
	}
	return Result{Text: content, Kind: "text"}
}

// LooksLikeCode reports whether the whole blob looks like a code-only paste.
func LooksLikeCode(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	if hasFence(t) {
		return true
	}
	lines := strings.Split(t, "\n")
	codeHits, nonEmpty := 0, 0
	for _, ln := range lines {
		sc := lineScore(ln)
		if strings.TrimSpace(ln) == "" {
			continue
		}
		nonEmpty++
		if sc > 0 {
			codeHits += sc
		}
	}
	if nonEmpty == 0 {
		return false
	}
	return codeHits >= 3 || float64(codeHits)/float64(nonEmpty) >= 0.4
}

func hasFence(s string) bool {
	return strings.Contains(s, "```")
}

func wrapFence(body, lang string) string {
	b := strings.TrimRight(body, "\n")
	if lang != "" {
		return "```" + lang + "\n" + b + "\n```"
	}
	return "```\n" + b + "\n```"
}

func guessLang(s string) string {
	t := strings.TrimSpace(s)
	low := strings.ToLower(t)
	switch {
	case strings.Contains(low, "package main") || strings.Contains(t, "func "):
		return "go"
	case strings.Contains(low, "def ") || strings.HasPrefix(low, "import ") && strings.Contains(low, "print("):
		return "python"
	case strings.Contains(t, "console.log") || strings.Contains(t, "=>") || strings.Contains(low, "const ") || strings.Contains(low, "let "):
		return "javascript"
	case strings.Contains(t, "#!/bin/bash") || strings.Contains(t, "#!/usr/bin/env bash") ||
		strings.Contains(low, "docker ") || strings.Contains(low, "curl ") || strings.Contains(low, "chmod ") ||
		strings.Contains(low, "docker-compose") || strings.HasPrefix(low, "services:") || strings.Contains(t, "-v /"):
		return "bash"
	case strings.HasPrefix(strings.TrimSpace(t), "SELECT ") || strings.Contains(low, " from "):
		return "sql"
	case strings.Contains(t, "#include") || strings.Contains(t, "std::"):
		return "cpp"
	case strings.Contains(t, "public class") || strings.Contains(t, "System.out"):
		return "java"
	case strings.Contains(t, "<html") || strings.Contains(t, "</div>"):
		return "html"
	case strings.Contains(t, "fn ") && strings.Contains(t, "let "):
		return "rust"
	case looksLikeSecretLine(t) || looksLikeTokenBlob(t):
		return "text"
	default:
		return ""
	}
}

// looksLikeSecretLine: API token / JWT / cookie / PAT on one line — fence for one-click copy.
func looksLikeSecretLine(l string) bool {
	l = strings.TrimSpace(l)
	if l == "" || len(l) < 20 {
		return false
	}
	low := strings.ToLower(l)
	prefixes := []string{
		"dckr_pat_", "ghp_", "gho_", "github_pat_", "sk-", "rk-", "ak-",
		"eyj", "bearer ", "basic ", "token=", "api_key=", "apikey=",
		"at_", "uid_", "xox", "whsec_", "shpat_",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	// JWT shape
	if strings.Count(l, ".") >= 2 && strings.HasPrefix(l, "eyJ") && len(l) > 40 {
		return true
	}
	// Long cookie / query-like secret (many ; or =, almost no CJK)
	han := 0
	for _, r := range l {
		if unicode.Is(unicode.Han, r) {
			han++
		}
	}
	if han == 0 && len(l) >= 32 {
		if strings.Count(l, "=") >= 2 || strings.Count(l, ";") >= 2 {
			return true
		}
		// hex / base64-ish opaque key
		alnum := 0
		for _, r := range l {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
				alnum++
			}
		}
		if alnum >= len(l)*9/10 && len(l) >= 24 {
			return true
		}
	}
	return false
}

func looksLikeTokenBlob(l string) bool {
	return looksLikeSecretLine(l)
}

// lineScore: >0 code-ish, <0 prose-ish, 0 neutral/blank.
func lineScore(raw string) int {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	indent := 0
	for _, r := range raw {
		if r == ' ' {
			indent++
		} else if r == '\t' {
			indent += 4
		} else {
			break
		}
	}
	l := strings.TrimSpace(raw)

	// Prose / Chinese tutorial cues
	prosePrefixes := []string{
		"步骤", "首先", "然后", "接着", "最后", "注意", "说明", "例如", "如下", "下面",
		"你可以", "我们可以", "这里", "此时", "如果", "建议", "总结", "原因", "问题",
		"答案", "解析", "解释", "当然", "其实", "另外", "此外", "总之", "所以",
		"Step ", "First,", "Then,", "Next,", "Finally,", "Note:", "Note that",
		"Here is", "Here's", "You can", "We can", "This will", "For example",
	}
	for _, p := range prosePrefixes {
		if strings.HasPrefix(l, p) || strings.HasPrefix(strings.ToLower(l), strings.ToLower(p)) {
			return -3
		}
	}
	runes := []rune(l)
	han, punct := 0, 0
	for _, r := range runes {
		if unicode.Is(unicode.Han, r) {
			han++
		}
		if strings.ContainsRune("。！？；，、", r) {
			punct++
		}
	}
	if han >= 8 || punct >= 1 && han >= 3 {
		// Numbered Chinese step "1. 打开设置" — prose
		if looksLikeNumberedProse(l) {
			return -2
		}
		if indent < 2 {
			return -2
		}
	}
	if looksLikeNumberedProse(l) && han > 0 {
		return -2
	}

	// Secrets / tokens / cookies — always strong code (one-line copy box)
	if looksLikeSecretLine(l) {
		return 3
	}

	score := 0
	if indent >= 4 {
		score += 2
	} else if indent >= 2 {
		score++
	}

	low := strings.ToLower(l)
	switch {
	case strings.HasPrefix(l, "#!/"):
		score += 3
	case strings.HasPrefix(l, "$ ") || strings.HasPrefix(l, "% ") || strings.HasPrefix(l, "PS "):
		score += 2
	case strings.HasPrefix(l, "C:\\") || strings.HasPrefix(l, "> "):
		score += 2
	case strings.HasPrefix(low, "func ") || strings.HasPrefix(low, "def ") || strings.HasPrefix(low, "class ") ||
		strings.HasPrefix(low, "import ") || strings.HasPrefix(low, "from ") || strings.HasPrefix(low, "package ") ||
		strings.HasPrefix(low, "using ") || strings.HasPrefix(low, "#include") || strings.HasPrefix(low, "public ") ||
		strings.HasPrefix(low, "private ") || strings.HasPrefix(low, "protected ") || strings.HasPrefix(low, "const ") ||
		strings.HasPrefix(low, "let ") || strings.HasPrefix(low, "var ") || strings.HasPrefix(low, "fn ") ||
		strings.HasPrefix(low, "type ") || strings.HasPrefix(low, "interface ") || strings.HasPrefix(low, "export ") ||
		strings.HasPrefix(low, "async ") || strings.HasPrefix(low, "await ") || strings.HasPrefix(low, "return ") ||
		strings.HasPrefix(low, "SELECT ") || strings.HasPrefix(low, "INSERT ") || strings.HasPrefix(low, "UPDATE ") ||
		strings.HasPrefix(low, "DELETE ") || strings.HasPrefix(low, "CREATE ") || strings.HasPrefix(low, "ALTER "):
		score += 2
	}

	if strings.HasPrefix(l, "//") || strings.HasPrefix(l, "/*") || strings.HasPrefix(l, "* ") || strings.HasPrefix(l, "-- ") {
		score++
	}
	if strings.ContainsAny(l, "{}[];") || strings.HasSuffix(l, "{") || strings.HasSuffix(l, ";") ||
		strings.HasSuffix(l, "\\") || strings.Contains(l, "=>") || strings.Contains(l, "::") {
		score++
	}
	if strings.Count(l, "(") > 0 && strings.Count(l, ")") > 0 && (strings.Contains(l, "=") || strings.Contains(l, ".")) {
		score++
	}
	// Shell / path / docker compose flags
	shellCmds := []string{
		"sudo ", "npm ", "yarn ", "pip ", "docker ", "docker-compose ", "git ", "curl ", "wget ",
		"kubectl ", "go ", "cargo ", "chmod ", "chown ", "mkdir ", "rm ", "cp ", "mv ", "ln ",
		"ssh ", "scp ", "rsync ", "systemctl ", "apt ", "yum ", "brew ",
	}
	for _, c := range shellCmds {
		if strings.HasPrefix(low, c) {
			score += 3
			break
		}
	}
	// docker run continuation / compose yaml
	if strings.HasPrefix(l, "-v ") || strings.HasPrefix(l, "-p ") || strings.HasPrefix(l, "-e ") ||
		strings.HasPrefix(l, "--name ") || strings.HasPrefix(l, "--restart ") || strings.HasPrefix(l, "--network ") ||
		strings.HasPrefix(l, "-d ") || strings.HasPrefix(low, "image:") || strings.HasPrefix(low, "container_name:") ||
		strings.HasPrefix(low, "network_mode:") || strings.HasPrefix(low, "ports:") || strings.HasPrefix(low, "volumes:") ||
		strings.HasPrefix(low, "services:") || strings.HasPrefix(low, "restart:") || strings.HasPrefix(low, "name:") {
		score += 3
	}
	// Absolute host/container paths, image refs, http(s), regex rewrite rules
	if strings.HasPrefix(l, "/") && (strings.Contains(l, "/Docker/") || strings.Contains(l, "/vol") ||
		strings.Count(l, "/") >= 2) && han == 0 {
		score += 2
	}
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		score += 2
	}
	if strings.Contains(l, "/") && strings.Contains(l, ":") && !strings.ContainsAny(l, " \t") &&
		han == 0 && len(l) < 120 && (strings.Contains(l, "latest") || strings.Count(l, "/") >= 1) {
		// image ref: user/repo:tag
		score += 2
	}
	if strings.HasPrefix(l, "^") || strings.Contains(l, "\\1") || strings.Contains(l, "\\U\\") ||
		(strings.HasPrefix(l, "S0") && strings.Contains(l, "E\\")) {
		score += 2
	}
	if strings.HasSuffix(strings.TrimSpace(l), "\\") {
		score += 2
	}
	if strings.Contains(l, "./") || strings.Contains(l, "../") {
		score++
	}

	return score
}

func looksLikeNumberedProse(l string) bool {
	// "1. xxx" / "1、xxx" / "(1) xxx"
	if len(l) < 3 {
		return false
	}
	i := 0
	for i < len(l) && l[i] >= '0' && l[i] <= '9' {
		i++
	}
	if i == 0 {
		return false
	}
	rest := l[i:]
	return strings.HasPrefix(rest, ". ") || strings.HasPrefix(rest, "、") || strings.HasPrefix(rest, ") ")
}

func fenceCodeIslands(content string) (out string, hadProse, hadCode bool) {
	lines := strings.Split(content, "\n")
	var b strings.Builder
	i := 0
	writeProse := func(chunk []string) {
		if len(chunk) == 0 {
			return
		}
		hadProse = true
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(strings.Join(chunk, "\n"))
	}
	writeCode := func(chunk []string) {
		if len(chunk) == 0 {
			return
		}
		hadCode = true
		body := strings.TrimRight(strings.Join(chunk, "\n"), "\n")
		lang := guessLang(body)
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(wrapFence(body, lang))
	}

	for i < len(lines) {
		sc := lineScore(lines[i])
		if sc <= 0 {
			// Collect prose until a code run starts
			start := i
			for i < len(lines) {
				if isCodeRunStart(lines, i) {
					break
				}
				i++
			}
			writeProse(lines[start:i])
			continue
		}
		// Code run
		start := i
		i++
		for i < len(lines) {
			s := lineScore(lines[i])
			if s > 0 {
				i++
				continue
			}
			if s == 0 {
				// Allow single blank inside code if next line is still code
				if i+1 < len(lines) && lineScore(lines[i+1]) > 0 {
					i++
					continue
				}
				break
			}
			break
		}
		chunk := lines[start:i]
		// Need at least 2 non-empty code lines, or 1 strong line
		nonEmpty, strong := 0, 0
		for _, ln := range chunk {
			s := lineScore(ln)
			if strings.TrimSpace(ln) == "" {
				continue
			}
			nonEmpty++
			if s >= 2 {
				strong++
			}
		}
		if nonEmpty >= 2 || strong >= 1 && nonEmpty >= 1 {
			writeCode(chunk)
		} else {
			writeProse(chunk)
		}
	}
	return b.String(), hadProse, hadCode
}

func isCodeRunStart(lines []string, i int) bool {
	if i >= len(lines) {
		return false
	}
	if lineScore(lines[i]) <= 0 {
		return false
	}
	// Prefer starting a fence when next line also code-ish, or this line is strong
	if lineScore(lines[i]) >= 2 {
		return true
	}
	if i+1 < len(lines) && lineScore(lines[i+1]) > 0 {
		return true
	}
	return false
}
