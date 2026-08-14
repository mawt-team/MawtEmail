package api

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/store"
)

// noCloudLimit 当 limits.cloud_max_file_bytes=0(不限)时使用的占位值。
const noCloudLimit = 1 << 30

// cloudFileTTL 云文件下载链接默认有效期(30 天)。
const cloudFileTTL = 30 * 24 * time.Hour

// cloudRetainGrace 链接过期后的服务器保留宽限期:这段时间内文件仍在,所有者可续期取回
// (对标网易付费项「超大附件过期取回」,本项目默认免费提供)。
const cloudRetainGrace = 30 * 24 * time.Hour

// cloudFileRequest 是云文件更新请求体(重命名 / 长期保留)。
type cloudFileRequest struct {
	Filename    string `json:"filename"`
	IsPermanent *bool  `json:"is_permanent"`
}

// handleListCloudFiles 返回当前用户仍保留在服务器上的云文件(含可取回的过期文件)。
// 支持 folder_id 查询参数,不传表示根目录。
func (s *Server) handleListCloudFiles(w http.ResponseWriter, r *http.Request) {
	var folderID *int64
	if v := r.URL.Query().Get("folder_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			folderID = &id
		}
	}
	list, err := s.store.ListCloudFiles(r.Context(), currentUserID(r), folderID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮箱空间文件失败")
		return
	}
	writeList(w, list)
}

// handleCloudUsage 返回云空间用量概览(账户级额度优先)。
func (s *Server) handleCloudUsage(w http.ResponseWriter, r *http.Request) {
	used, count, err := s.store.CloudUsage(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询云空间用量失败")
		return
	}
	maxFile := s.cfg.Limits.CloudMaxFileBytes
	cloudQuota := s.cfg.Limits.CloudQuotaBytes
	ttlDays := int(cloudFileTTL / (24 * time.Hour))
	retainDays := int(cloudRetainGrace / (24 * time.Hour))
	if u := s.currentUser(r); u != nil {
		maxFile = limitValueInt64(u.CloudMaxFileBytes, maxFile)
		cloudQuota = limitValueInt64(u.CloudQuotaBytes, cloudQuota)
		if v := limitValueInt(u.CloudTTLDays, 0); v > 0 {
			ttlDays = v
		}
		if v := limitValueInt(u.CloudRetainDays, 0); v > 0 {
			retainDays = v
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"used_bytes":        used,
		"file_count":        count,
		"max_file_bytes":    maxFile,
		"ttl_days":          ttlDays,
		"retain_days":       retainDays,
		"cloud_quota_bytes": cloudQuota,
	})
}

// handleUploadCloudFile 上传云附件(multipart file),返回下载链接信息。
func (s *Server) handleUploadCloudFile(w http.ResponseWriter, r *http.Request) {
	maxCloud := s.cfg.Limits.CloudMaxFileBytes
	if maxCloud == 0 {
		maxCloud = noCloudLimit
	}
	// 账户级覆盖
	if u := s.currentUser(r); u != nil {
		v := limitValueInt64(u.CloudMaxFileBytes, s.cfg.Limits.CloudMaxFileBytes)
		if v > 0 {
			maxCloud = v
		}
		// 云空间总配额检查
		cloudQuota := limitValueInt64(u.CloudQuotaBytes, s.cfg.Limits.CloudQuotaBytes)
		if cloudQuota > 0 {
			used, _, _ := s.store.CloudUsage(r.Context(), u.ID)
			if used >= cloudQuota {
				writeErr(w, http.StatusBadRequest, "云空间已达上限")
				return
			}
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCloud+(1<<20))
	if err := r.ParseMultipartForm(maxCloud); err != nil {
		// 文案中的上限跟随实际配置,避免误导排查
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("请上传文件(单文件 ≤ %dMB)", (maxCloud+(1<<20)-1)/(1<<20)))
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "请提供 file 字段")
		return
	}
	defer file.Close()

	filename := mailparse.SanitizeFilename(header.Filename)
	if filename == "" {
		filename = "cloud-file"
	}
	data, err := io.ReadAll(io.LimitReader(file, maxCloud+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "读取文件失败")
		return
	}
	if int64(len(data)) > maxCloud {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("文件过大(上限 %dMB)", maxCloud/(1024*1024)))
		return
	}

	ct := strings.TrimSpace(header.Header.Get("Content-Type"))
	if ct == "" || strings.HasPrefix(ct, "application/octet-stream") {
		if ext := strings.ToLower(filepath.Ext(filename)); ext != "" {
			if t := mime.TypeByExtension(ext); t != "" {
				ct = t
			}
		}
	}
	if ct == "" {
		ct = "application/octet-stream"
	}

	// 读取可选 folder_id(上传时归属到当前文件夹)
	var folderID *int64
	if v := r.MultipartForm.Value["folder_id"]; len(v) > 0 && v[0] != "" {
		if id, err := strconv.ParseInt(v[0], 10, 64); err == nil {
			folderID = &id
		}
	}

	// 存储文件名:随机令牌(十六进制),避免重名与路径注入
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		writeErr(w, http.StatusInternalServerError, "生成令牌失败")
		return
	}
	token := hex.EncodeToString(tokenBytes)
	rel, err := s.storage.SaveCloudFile(token, data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存文件失败")
		return
	}
	tokenHash := sha256Hex(token)
	expires := time.Now().Add(cloudFileTTL)
	retain := expires.Add(cloudRetainGrace)
	cloudQuota := s.cfg.Limits.CloudQuotaBytes
	if u := s.currentUser(r); u != nil {
		cloudQuota = limitValueInt64(u.CloudQuotaBytes, cloudQuota)
	}
	cf, err := s.store.CreateCloudFileWithinQuota(r.Context(), currentUserID(r), cloudQuota, &store.CloudFile{
		UserID:      currentUserID(r),
		FolderID:    folderID,
		Filename:    filename,
		ContentType: ct,
		SizeBytes:   int64(len(data)),
		StorageRel:  rel,
		TokenHash:   tokenHash,
		ExpiresAt:   expires,
		RetainUntil: &retain,
	})
	if err != nil {
		_ = s.storage.DeleteCloudFile(rel)
		if errors.Is(err, store.ErrQuotaExceeded) {
			writeErr(w, http.StatusBadRequest, "cloud storage quota exceeded")
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "invalid cloud folder")
			return
		}
		writeErr(w, http.StatusInternalServerError, "登记文件失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         cf.ID,
		"filename":   cf.Filename,
		"size_bytes": cf.SizeBytes,
		"expires_at": cf.ExpiresAt.Format(time.RFC3339),
		"url":        "/api/v1/cloud-files/" + strconv.FormatInt(cf.ID, 10) + "/download?token=" + token,
	})
}

// handleDownloadCloudFile 公开下载云附件(令牌校验,无 JWT)。
func (s *Server) handleDownloadCloudFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的文件 ID")
		return
	}
	token := r.URL.Query().Get("token")
	if token == "" {
		writeErr(w, http.StatusUnauthorized, "缺少下载令牌")
		return
	}
	cf, err := s.store.GetCloudFileByToken(r.Context(), sha256Hex(token))
	if errors.Is(err, store.ErrNotFound) || cf == nil || cf.ID != id {
		writeErr(w, http.StatusNotFound, "文件不存在或令牌无效")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	if time.Now().After(cf.ExpiresAt) {
		writeErr(w, http.StatusGone, "链接已过期")
		return
	}
	f, err := s.storage.OpenCloudFile(cf.StorageRel)
	if err != nil {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	defer f.Close()
	_ = s.store.IncrementCloudDownload(r.Context(), cf.ID)

	enc := strings.ReplaceAll(url.PathEscape(cf.Filename), "+", "%20")
	w.Header().Set("Content-Type", cf.ContentType)
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+enc)
	// ServeContent 负责 Accept-Ranges / Range / If-Range 处理,支持断点续传与多线程下载
	// (对标网易付费项「附件极速下载」,本项目默认开启)。
	// 直接流式发送文件句柄,大文件不再全量读入内存。
	http.ServeContent(w, r, cf.Filename, cf.CreatedAt, f)
}

// handleUpdateCloudFile 更新云文件(重命名 / 长期保留开关)。
func (s *Server) handleUpdateCloudFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的文件 ID")
		return
	}
	var req cloudFileRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	if name := mailparse.SanitizeFilename(strings.TrimSpace(req.Filename)); name != "" {
		if err := s.store.RenameCloudFile(r.Context(), uid, uid, id, name); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeErr(w, http.StatusNotFound, "文件不存在")
				return
			}
			writeErr(w, http.StatusInternalServerError, "重命名失败")
			return
		}
	}
	if req.IsPermanent != nil {
		if err := s.store.SetCloudPermanent(r.Context(), uid, uid, id, *req.IsPermanent); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeErr(w, http.StatusNotFound, "文件不存在")
				return
			}
			writeErr(w, http.StatusInternalServerError, "更新失败")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleRenewCloudFile 过期取回:重置链接有效期与保留期,返回新的下载链接有效期。
// 下载令牌不变(仍是上传时那一份),因此正文里的旧链接续期后即可重新下载。
func (s *Server) handleRenewCloudFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的文件 ID")
		return
	}
	uid := currentUserID(r)
	cf, err := s.store.RenewCloudFile(r.Context(), uid, uid, id, cloudFileTTL, cloudRetainGrace)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "文件不存在或已超出可取回期限")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "取回失败")
		return
	}
	writeJSON(w, http.StatusOK, cf)
}

// handleOwnerDownloadCloudFile 所有者下载(JWT 鲉权,不依赖令牌与链接有效期),云文件页使用。
func (s *Server) handleOwnerDownloadCloudFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的文件 ID")
		return
	}
	cf, err := s.store.GetCloudFile(r.Context(), currentUserID(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	data, err := s.storage.ReadCloudFile(cf.StorageRel)
	if err != nil {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	enc := strings.ReplaceAll(url.PathEscape(cf.Filename), "+", "%20")
	w.Header().Set("Content-Type", cf.ContentType)
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+enc)
	http.ServeContent(w, r, cf.Filename, cf.CreatedAt, bytes.NewReader(data))
}

// handleDeleteCloudFile 删除云附件(软删 + 物理删除)。
func (s *Server) handleDeleteCloudFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的文件 ID")
		return
	}
	uid := currentUserID(r)
	rel, err := s.store.DeleteCloudFile(r.Context(), uid, uid, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "删除失败")
		return
	}
	_ = s.storage.DeleteCloudFile(rel)
	w.WriteHeader(http.StatusNoContent)
}

// handleListCloudFolders 列出当前用户某父目录下的文件夹。
func (s *Server) handleListCloudFolders(w http.ResponseWriter, r *http.Request) {
	var parentID *int64
	if v := r.URL.Query().Get("parent_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			parentID = &id
		}
	}
	list, err := s.store.ListCloudFolders(r.Context(), currentUserID(r), parentID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询文件夹失败")
		return
	}
	writeList(w, list)
}

// handleCreateCloudFolder 新建文件夹。
func (s *Server) handleCreateCloudFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ParentID *int64 `json:"parent_id"`
		Name     string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "请输入文件夹名称")
		return
	}
	uid := currentUserID(r)
	f, err := s.store.CreateCloudFolder(r.Context(), uid, uid, req.ParentID, name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建文件夹失败")
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// handleRenameCloudFolder 重命名文件夹。
func (s *Server) handleRenameCloudFolder(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的文件夹 ID")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "请输入文件夹名称")
		return
	}
	uid := currentUserID(r)
	if err := s.store.RenameCloudFolder(r.Context(), uid, uid, id, name); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "文件夹不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "重命名失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleDeleteCloudFolder 删除空文件夹。
func (s *Server) handleDeleteCloudFolder(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的文件夹 ID")
		return
	}
	uid := currentUserID(r)
	if err := s.store.DeleteCloudFolder(r.Context(), uid, uid, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "文件夹不存在")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleMoveCloudFile 移动文件到指定文件夹。
func (s *Server) handleMoveCloudFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的文件 ID")
		return
	}
	var req struct {
		FolderID *int64 `json:"folder_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	if err := s.store.MoveCloudFile(r.Context(), uid, uid, id, req.FolderID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "文件不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "移动失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"moved": true})
}

// sha256Hex 计算字符串的 sha256 十六进制摘要(令牌哈希)。
func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
