package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListNotes 返回用户笔记。
func (s *Server) handleListNotes(w http.ResponseWriter, r *http.Request) {
	ns, err := s.store.ListNotes(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询笔记失败")
		return
	}
	writeList(w, ns)
}

// handleCreateNote 创建笔记。账户级上限检查。
func (s *Server) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if strings.TrimSpace(req.Title) == "" && strings.TrimSpace(req.Body) == "" {
		writeErr(w, http.StatusBadRequest, "请提供笔记内容")
		return
	}
	// 账户级上限检查
	if u := s.currentUser(r); u != nil {
		if max := limitValueInt(u.MaxNotes, 0); max > 0 {
			cnt, _ := s.store.CountNotesByUser(r.Context(), currentUserID(r))
			if cnt >= max {
				writeErr(w, http.StatusBadRequest,
					fmt.Sprintf("笔记已达上限 %d 篇", max))
				return
			}
		}
	}
	n, err := s.store.CreateNote(r.Context(), currentUserID(r), currentUserID(r), &store.Note{
		Title: req.Title,
		Body:  req.Body,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建笔记失败")
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// handleUpdateNote 更新笔记。
func (s *Server) handleUpdateNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的笔记 ID")
		return
	}
	var req struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	n, err := s.store.UpdateNote(r.Context(), currentUserID(r), currentUserID(r), id, &store.Note{
		Title: req.Title,
		Body:  req.Body,
	})
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "笔记不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新笔记失败")
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// handleDeleteNote 删除笔记。
func (s *Server) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的笔记 ID")
		return
	}
	if err := s.store.DeleteNote(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除笔记失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
