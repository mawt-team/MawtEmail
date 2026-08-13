package api

import (
	"net/http"
	"regexp"
	"strings"
)

// 自定义文件夹名校验:与 storage.folderRe / imap.validMailboxName 一致(小写字母/数字/_/-,≤32)。
var customFolderRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// reservedFolderNames 是内置文件夹与只读虚拟视图名,不可被用户自定义文件夹占用。
var reservedFolderNames = map[string]bool{
	"inbox": true, "sent": true, "trash": true, "drafts": true, "spam": true, "archive": true,
	allSentFolder: true, unreadFolder: true, starredFolder: true, recentFolder: true,
}

// handleListFolders 返回用户自定义文件夹列表(与 IMAP LIST 共享 imap_state 登记)。
func (s *Server) handleListFolders(w http.ResponseWriter, r *http.Request) {
	fs, err := s.store.ListImapMailboxes(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询文件夹失败")
		return
	}
	writeList(w, fs)
}

// handleCreateFolder 创建自定义文件夹(与 IMAP CREATE 同语义,注册到 imap_state)。
func (s *Server) handleCreateFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	name := strings.ToLower(strings.TrimSpace(req.Name))
	if !customFolderRe.MatchString(name) || reservedFolderNames[name] {
		writeErr(w, http.StatusBadRequest, "无效的文件夹名(1-32 位小写字母/数字/_/-)")
		return
	}
	if _, err := s.store.CreateImapMailbox(r.Context(), currentUserID(r), name); err != nil {
		writeErr(w, http.StatusInternalServerError, "创建文件夹失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}

// handleRenameFolder 重命名自定义文件夹(imap_state 与 mail_messages 同步)。
func (s *Server) handleRenameFolder(w http.ResponseWriter, r *http.Request) {
	from := strings.ToLower(r.PathValue("name"))
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	to := strings.ToLower(strings.TrimSpace(req.Name))
	if !customFolderRe.MatchString(to) || reservedFolderNames[to] {
		writeErr(w, http.StatusBadRequest, "无效的文件夹名(1-32 位小写字母/数字/_/-)")
		return
	}
	if err := s.store.RenameImapMailbox(r.Context(), currentUserID(r), currentUserID(r), from, to); err != nil {
		writeErr(w, http.StatusInternalServerError, "重命名失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": to})
}

// handleDeleteFolder 删除自定义文件夹:其中邮件永久删除并释放配额(与 IMAP DELETE 语义一致)。
func (s *Server) handleDeleteFolder(w http.ResponseWriter, r *http.Request) {
	folder := strings.ToLower(r.PathValue("name"))
	uid := currentUserID(r)
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	msgs, err := s.store.ListMailboxMails(r.Context(), uid, folder)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询文件夹邮件失败")
		return
	}
	for _, m := range msgs {
		if err := s.store.DeleteMail(r.Context(), uid, uid, m.ID); err != nil {
			continue
		}
		_ = s.storage.DeleteMessage(domainName, u.LocalPart, m.MaildirRel)
		_ = s.store.AdjustUsedBytes(r.Context(), uid, uid, -m.SizeBytes)
	}
	if err := s.store.DeleteImapMailbox(r.Context(), uid, uid, folder); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除文件夹失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// isValidFolder 判断文件夹名是否可用于列表查询/移动目标:
// 内置白名单 + 只读虚拟视图 + 用户自定义文件夹(需属于当前用户)。
func (s *Server) isValidFolder(r *http.Request, folder string) bool {
	if validFolders[folder] || virtualFolders[folder] {
		return true
	}
	if !customFolderRe.MatchString(folder) {
		return false
	}
	exists, err := s.store.MailboxExists(r.Context(), currentUserID(r), folder)
	return err == nil && exists
}

// canMoveTo 判断文件夹是否可作为移动目标(虚拟视图为只读聚合,不可)。
func (s *Server) canMoveTo(r *http.Request, folder string) bool {
	return s.isValidFolder(r, folder) && !virtualFolders[folder]
}
