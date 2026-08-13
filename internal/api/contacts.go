package api

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListContacts 分页返回通讯录。
func (s *Server) handleListContacts(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, err := s.store.ListContacts(r.Context(), currentUserID(r), page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询通讯录失败")
		return
	}
	writeItems(w, items)
}

// handleSuggestContacts 按前缀建议联系人(写信自动补全)。
func (s *Server) handleSuggestContacts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	items, err := s.store.SuggestContacts(r.Context(), currentUserID(r), q, 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询建议失败")
		return
	}
	writeItems(w, items)
}

// handleStarContact 设置/取消联系人星标(常用联系人)。
func (s *Server) handleStarContact(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的联系人 ID")
		return
	}
	var req struct {
		Starred bool `json:"starred"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	if err := s.store.SetContactStarred(r.Context(), uid, uid, id, req.Starred); err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "联系人不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "更新失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleBatchDeleteContacts 批量删除联系人。
func (s *Server) handleBatchDeleteContacts(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, "请提供要删除的联系人 ID")
		return
	}
	uid := currentUserID(r)
	n, err := s.store.DeleteContacts(r.Context(), uid, uid, req.IDs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "删除失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"deleted": n})
}

// contactRequest 是联系人写入请求体(创建/更新)。
type contactRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Company  string `json:"company"`
	Note     string `json:"note"`
	Birthday string `json:"birthday"` // yyyy-MM-dd,可空
}

// toContactInput 把请求体转为 store 写入结构。
func (req *contactRequest) toContactInput() store.ContactInput {
	in := store.ContactInput{
		Email:   strings.TrimSpace(req.Email),
		Name:    req.Name,
		Phone:   req.Phone,
		Company: req.Company,
		Note:    req.Note,
	}
	if req.Birthday != "" {
		if d, err := time.Parse("2006-01-02", req.Birthday); err == nil {
			in.Birthday = &d
		}
	}
	return in
}

// handleCreateContact 添加联系人。
func (s *Server) handleCreateContact(w http.ResponseWriter, r *http.Request) {
	var req contactRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Email) == "" {
		writeErr(w, http.StatusBadRequest, "请提供邮箱地址")
		return
	}
	if err := domain.ValidateAddress(req.Email); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮箱地址")
		return
	}
	c, err := s.store.CreateContact(r.Context(), currentUserID(r), currentUserID(r), req.toContactInput())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "添加联系人失败")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// handleUpdateContact 更新联系人。
func (s *Server) handleUpdateContact(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的联系人 ID")
		return
	}
	var req contactRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Email) == "" {
		writeErr(w, http.StatusBadRequest, "请提供邮箱地址")
		return
	}
	if err := domain.ValidateAddress(req.Email); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮箱地址")
		return
	}
	c, err := s.store.UpdateContact(r.Context(), currentUserID(r), currentUserID(r), id, req.toContactInput())
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "联系人不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新联系人失败")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// handleDeleteContact 删除联系人。
func (s *Server) handleDeleteContact(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的联系人 ID")
		return
	}
	if err := s.store.DeleteContact(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除联系人失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleExportContacts 导出全部通讯录为 vCard 文件(contacts.vcf)。
func (s *Server) handleExportContacts(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	// 分页取全量(单页上限 200)
	var all []store.Contact
	for page := 1; ; page++ {
		items, err := s.store.ListContacts(r.Context(), uid, page, 200)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "导出通讯录失败")
			return
		}
		all = append(all, items...)
		if len(items) < 200 {
			break
		}
	}
	var b strings.Builder
	for i := range all {
		b.WriteString(contactToVCF(&all[i]))
	}
	w.Header().Set("Content-Type", "text/vcard; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="contacts.vcf"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, b.String())
}

// handleImportContacts 从 .vcf 文件导入通讯录(按邮箱去重 upsert)。
func (s *Server) handleImportContacts(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, (5<<20)+(1<<20))
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "请上传 .vcf 文件")
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "请上传 .vcf 文件")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 5<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "读取文件失败")
		return
	}

	uid := currentUserID(r)
	imported, skipped := 0, 0
	for _, block := range splitVCFBlocks(string(data)) {
		in, err := vcfToContact(block)
		if err != nil {
			skipped++
			continue
		}
		if _, err := s.store.CreateContact(r.Context(), uid, uid, in); err != nil {
			skipped++
			continue
		}
		imported++
	}
	writeJSON(w, http.StatusOK, map[string]int{"imported": imported, "skipped": skipped})
}

// splitVCFBlocks 把 vCard 文本按 BEGIN:VCARD...END:VCARD 拆成多张名片。
func splitVCFBlocks(data string) []string {
	var blocks []string
	var cur strings.Builder
	in := false
	for _, ln := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(ln)
		if strings.EqualFold(trimmed, "BEGIN:VCARD") {
			cur.Reset()
			cur.WriteString("BEGIN:VCARD\n")
			in = true
			continue
		}
		if in {
			cur.WriteString(ln + "\n")
			if strings.EqualFold(trimmed, "END:VCARD") {
				blocks = append(blocks, cur.String())
				in = false
			}
		}
	}
	return blocks
}
