package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/mawtemail/mawtemail/internal/store"
)

// taskRequest 是任务写入请求体(due_at / remind_at 为 RFC3339,可空)。
type taskRequest struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	DueAt       *string `json:"due_at"`
	RemindAt    *string `json:"remind_at"`
	Priority    *int    `json:"priority"` // 0=普通,1=重要,2=紧急
	Done        *bool   `json:"done"`
	MailID      *int64  `json:"mail_id"`
	Pinned      *bool   `json:"pinned"` // 标为待办时置顶
}

func (req *taskRequest) toTask() *store.Task {
	t := &store.Task{Title: req.Title, Description: req.Description}
	parse := func(v *string) *time.Time {
		if v == nil || *v == "" {
			return nil
		}
		if d, err := time.Parse(time.RFC3339, *v); err == nil {
			return &d
		}
		return nil
	}
	t.DueAt = parse(req.DueAt)
	t.RemindAt = parse(req.RemindAt)
	if req.Priority != nil && *req.Priority >= 0 && *req.Priority <= 2 {
		t.Priority = *req.Priority
	}
	if req.Done != nil {
		t.Done = *req.Done
	}
	if req.Pinned != nil {
		t.Pinned = *req.Pinned
	}
	if req.MailID != nil {
		t.MailRef = *req.MailID
	}
	return t
}

// handleListTasks 返回用户待办任务(默认不含已完成;all=1 时包含)。
func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	all := r.URL.Query().Get("all") == "1"
	ts, err := s.store.ListTasks(r.Context(), currentUserID(r), all)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询任务失败")
		return
	}
	writeList(w, ts)
}

// handleCreateTask 创建待办任务。
func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req taskRequest
	if err := decodeJSON(r, &req); err != nil || req.Title == "" {
		writeErr(w, http.StatusBadRequest, "请提供任务内容")
		return
	}
	t, err := s.store.CreateTask(r.Context(), currentUserID(r), currentUserID(r), req.toTask())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建任务失败")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// handleUpdateTask 更新任务标题/截止时间。
func (s *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的任务 ID")
		return
	}
	var req taskRequest
	if err := decodeJSON(r, &req); err != nil || req.Title == "" {
		writeErr(w, http.StatusBadRequest, "请提供任务内容")
		return
	}
	t, err := s.store.UpdateTask(r.Context(), currentUserID(r), currentUserID(r), id, req.toTask())
	if err == store.ErrNotFound {
		writeErr(w, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新任务失败")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// handleToggleTaskDone 切换任务完成状态或置顶(两者均为可选,传哪个改哪个)。
func (s *Server) handleToggleTaskDone(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的任务 ID")
		return
	}
	var req struct {
		Done   *bool `json:"done"`
		Pinned *bool `json:"pinned"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	if req.Done != nil {
		if err := s.store.ToggleTaskDone(r.Context(), uid, uid, id, *req.Done); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新任务失败")
			return
		}
	}
	if req.Pinned != nil {
		if err := s.store.SetTaskPinned(r.Context(), uid, uid, id, *req.Pinned); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新任务失败")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteTask 删除任务。
func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的任务 ID")
		return
	}
	if err := s.store.DeleteTask(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除任务失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
