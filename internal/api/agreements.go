package api

import (
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/mawt-dev/MawtEmail/internal/store"
	"golang.org/x/net/html/atom"
	xhtml "golang.org/x/net/html"
)

// ---- 管理端:协议维护(读 system.read,写 system.write) ----

// handleAdminListAgreements 返回全部协议(含禁用),按显示顺序排序。
func (s *Server) handleAdminListAgreements(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	list, total, err := s.store.ListAgreementsPaged(r.Context(), page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询协议失败")
		return
	}
	writePaged(w, list, total)
}

// handleAdminCreateAgreement 创建协议。
func (s *Server) handleAdminCreateAgreement(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Content   string `json:"content"`
		SortOrder int    `json:"sort_order"`
		IsEnabled bool   `json:"is_enabled"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, "请提供协议名称")
		return
	}
	a, err := s.store.CreateAgreement(r.Context(), currentUserID(r), &store.ServiceAgreement{
		Name:      strings.TrimSpace(req.Name),
		Content:   req.Content,
		SortOrder: req.SortOrder,
		IsEnabled: req.IsEnabled,
	})
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "同名协议已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建协议失败")
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// handleAdminUpdateAgreement 更新协议(名称/内容/顺序/启用)。
func (s *Server) handleAdminUpdateAgreement(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的协议 ID")
		return
	}
	var req struct {
		Name      string `json:"name"`
		Content   string `json:"content"`
		SortOrder int    `json:"sort_order"`
		IsEnabled bool   `json:"is_enabled"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, "请提供协议名称")
		return
	}
	err = s.store.UpdateAgreement(r.Context(), currentUserID(r), id, &store.ServiceAgreement{
		Name:      strings.TrimSpace(req.Name),
		Content:   req.Content,
		SortOrder: req.SortOrder,
		IsEnabled: req.IsEnabled,
	})
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "协议不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新协议失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleAdminDeleteAgreement 软删除协议。
func (s *Server) handleAdminDeleteAgreement(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的协议 ID")
		return
	}
	err = s.store.DeleteAgreement(r.Context(), currentUserID(r), id)
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "协议不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "删除协议失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// ---- 公开:客户端「关于我们」页 ----

// agreementBrief 是公开协议列表的轻量视图(不含正文/启用状态等管理字段)。
type agreementBrief struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

// handleListAgreements 返回启用中的协议列表(名称/ID/顺序,不含正文)。
func (s *Server) handleListAgreements(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListEnabledAgreements(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询协议失败")
		return
	}
	out := make([]agreementBrief, 0, len(list))
	for _, a := range list {
		out = append(out, agreementBrief{ID: a.ID, Name: a.Name, SortOrder: a.SortOrder})
	}
	writeList(w, out)
}

// htmlToParagraphs 把富文本 HTML(管理端协议编辑器产物)转为安全的段落 HTML:
// 仅保留文本与段落/换行语义,逐段转义输出,杜绝 XSS。
// 块级标签(p/div/h1-6/li/blockquote/tr)与 <br> 产生段落边界,script/style 内容整体跳过。
func htmlToParagraphs(raw string) string {
	doc, err := xhtml.Parse(strings.NewReader(raw))
	if err != nil {
		// 解析失败按纯文本兜底(与旧行为一致)
		return plainParagraphs(raw)
	}
	var paras []string
	var cur strings.Builder
	flush := func() {
		p := strings.TrimSpace(cur.String())
		if p != "" {
			paras = append(paras, p)
		}
		cur.Reset()
	}
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			// script/style 及内部内容整体跳过
			if n.DataAtom == atom.Script || n.DataAtom == atom.Style {
				return
			}
			block := n.DataAtom == atom.P || n.DataAtom == atom.Div || n.DataAtom == atom.Li ||
				n.DataAtom == atom.Blockquote || n.DataAtom == atom.Tr || n.DataAtom == atom.Table ||
				n.DataAtom == atom.Hr || (n.DataAtom >= atom.H1 && n.DataAtom <= atom.H6)
			if block && (cur.Len() > 0 || len(paras) > 0) {
				flush()
			}
			if n.DataAtom == atom.Br {
				flush()
			}
		}
		if n.Type == xhtml.TextNode {
			cur.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == xhtml.ElementNode && (n.DataAtom == atom.P || n.DataAtom == atom.Li ||
			n.DataAtom == atom.Blockquote || n.DataAtom == atom.Tr || (n.DataAtom >= atom.H1 && n.DataAtom <= atom.H6)) {
			flush()
		}
	}
	walk(doc)
	flush()
	if len(paras) == 0 {
		return plainParagraphs(raw)
	}
	var body strings.Builder
	for _, p := range paras {
		body.WriteString("<p>")
		body.WriteString(html.EscapeString(p))
		body.WriteString("</p>\n")
	}
	return body.String()
}

// plainParagraphs 纯文本 → 段落:按空行分段,段内换行转 <br>(兼容历史纯文本协议)。
func plainParagraphs(s string) string {
	var body strings.Builder
	for _, para := range strings.Split(s, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		body.WriteString("<p>")
		lines := strings.Split(html.EscapeString(para), "\n")
		body.WriteString(strings.Join(lines, "<br>"))
		body.WriteString("</p>\n")
	}
	return body.String()
}

// handleAgreementPage 渲染公开协议 HTML 页面(独立于 SPA,无鉴权)。
// 内容可能是富文本(管理端编辑器)或纯文本,统一转段落输出,杜绝 XSS。
func (s *Server) handleAgreementPage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的协议 ID")
		return
	}
	a, err := s.store.GetAgreement(r.Context(), id)
	if err != nil || !a.IsEnabled {
		writeErr(w, http.StatusNotFound, "协议不存在")
		return
	}
	body := htmlToParagraphs(a.Content)
	page := `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + html.EscapeString(a.Name) + `</title>
<style>
  :root { color-scheme: light dark; }
  * { box-sizing: border-box; }
  body { margin: 0; font-family: system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif; background: #0b0e14; color: #d7dce4; }
  .wrap { max-width: 720px; margin: 0 auto; padding: 48px 20px 72px; }
  h1 { font-size: 22px; font-weight: 600; color: #f2f4f7; margin: 0 0 24px; }
  p { font-size: 14px; line-height: 1.8; color: #b9c0cc; margin: 0 0 16px; }
  .brand { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; color: #8b93a1; margin-bottom: 32px; }
  .brand::before { content: ""; width: 18px; height: 18px; border-radius: 5px; background: #2563eb; display: inline-block; }
  @media (prefers-color-scheme: light) {
    body { background: #f7f8fa; color: #23272f; }
    h1 { color: #16181d; }
    p { color: #4b5160; }
    .brand { color: #7a8192; }
  }
</style>
</head>
<body>
<div class="wrap">
  <div class="brand">MawtEmail</div>
  <h1>` + html.EscapeString(a.Name) + `</h1>
` + body + `
</div>
</body>
</html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(page))
}
