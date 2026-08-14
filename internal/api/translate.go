package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/store"
)

// Translator 是邮件翻译服务接口(可插拔,当前实现 LibreTranslate)。
type Translator interface {
	// Translate 翻译文本,返回译文。target 为目标语言代码(如 zh/en)。
	Translate(ctx context.Context, text, target string) (string, error)
}

// LibreTranslator 调用自托管 LibreTranslate(零新依赖,HTTP JSON)。
type LibreTranslator struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewLibreTranslator 创建 LibreTranslate 翻译器。
func NewLibreTranslator(baseURL, apiKey string) *LibreTranslator {
	return &LibreTranslator{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		apiKey:  apiKey,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

// Translate 调用 /translate 接口翻译文本。
func (l *LibreTranslator) Translate(ctx context.Context, text, target string) (string, error) {
	if l.baseURL == "" {
		return "", errors.New("翻译服务未配置")
	}
	body, err := json.Marshal(map[string]any{
		"q":       text,
		"target":  target,
		"format":  "text",
		"api_key": l.apiKey,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.baseURL+"/translate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := l.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("翻译服务返回错误: " + resp.Status)
	}
	var out struct {
		TranslatedText string `json:"translatedText"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out); err != nil {
		return "", err
	}
	if out.TranslatedText == "" {
		return "", errors.New("翻译结果为空")
	}
	return out.TranslatedText, nil
}

// translatorFor 按配置返回翻译器;未配置返回 nil(前端隐藏翻译按钮)。
func (s *Server) translatorFor() Translator {
	if s.cfg.Translate.Provider == "libretranslate" {
		return NewLibreTranslator(s.cfg.Translate.BaseURL, s.cfg.Translate.APIKey)
	}
	return nil
}

// translateResponse 是翻译接口响应。
type translateResponse struct {
	Translated string `json:"translated"`
	Target     string `json:"target"`
	Source     string `json:"source"`
}

// handleTranslateMail 翻译一封邮件的纯文本正文(按界面语言目标)。
// 目标语言从请求 query 参数 target 指定(缺省 zh),未配置翻译服务时返回 503。
func (s *Server) handleTranslateMail(w http.ResponseWriter, r *http.Request) {
	tr := s.translatorFor()
	if tr == nil {
		writeErr(w, http.StatusServiceUnavailable, "翻译服务未启用")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	m, err := s.store.GetMail(r.Context(), currentUserID(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	if !s.requireMailUnlock(w, r, m.ID) {
		return
	}
	text := m.BodyText
	if strings.TrimSpace(text) == "" {
		writeErr(w, http.StatusBadRequest, "该邮件没有可翻译的文本")
		return
	}
	// 截断避免超大翻译请求(前 10KB)
	if len(text) > 10*1024 {
		text = text[:10*1024]
	}
	target := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("target")))
	if target == "" {
		target = "zh"
	}
	translated, err := tr.Translate(r.Context(), text, target)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "翻译失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, translateResponse{
		Translated: translated,
		Target:     target,
		Source:     "external",
	})
}
