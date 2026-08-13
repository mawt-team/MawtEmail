package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/store"
)

// handleListSavedSearches 返回用户保存的搜索。
func (s *Server) handleListSavedSearches(w http.ResponseWriter, r *http.Request) {
	ss, err := s.store.ListSavedSearches(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询保存的搜索失败")
		return
	}
	writeList(w, ss)
}

// handleCreateSavedSearch 保存搜索(name + query 为搜索条件 JSON)。
func (s *Server) handleCreateSavedSearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string          `json:"name"`
		Query json.RawMessage `json:"query"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "请提供名称")
		return
	}
	// 归一化:空对象保存为 {} 而非 null
	q := string(req.Query)
	if q == "" || q == "null" {
		q = "{}"
	}
	ss, err := s.store.CreateSavedSearch(r.Context(), currentUserID(r), currentUserID(r), &store.SavedSearch{
		Name:  req.Name,
		Query: q,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, http.StatusOK, ss)
}

// handleDeleteSavedSearch 删除保存的搜索。
func (s *Server) handleDeleteSavedSearch(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的 ID")
		return
	}
	if err := s.store.DeleteSavedSearch(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
