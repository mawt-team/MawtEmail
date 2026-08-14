package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CloudFile 是云附件(大文件独立存储,过期链接下载)。
// ExpiresAt 后链接失效但文件仍在;RetainUntil 前可由所有者续期取回。
type CloudFile struct {
	ID            int64      `json:"id"`
	UserID        int64      `json:"-"`
	FolderID      *int64     `json:"folder_id"` // 所属文件夹(NULL=根目录)
	Filename      string     `json:"filename"`
	ContentType   string     `json:"content_type"`
	SizeBytes     int64      `json:"size_bytes"`
	StorageRel    string     `json:"-"`
	TokenHash     string     `json:"-"`
	ExpiresAt     time.Time  `json:"expires_at"`
	RetainUntil   *time.Time `json:"retain_until"`
	IsPermanent   bool       `json:"is_permanent"`
	DownloadCount int64      `json:"download_count"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	Expired       bool       `json:"expired"` // 链接已过期(仍处于可取回期)
}

const cloudFileColumns = `id, user_id, folder_id, filename, content_type, size_bytes, storage_rel, token_hash, expires_at, retain_until, is_permanent, download_count, created_at, updated_at`

// scanCloudFile 从行扫描出一个云附件。
func scanCloudFile(row interface{ Scan(...any) error }, c *CloudFile) error {
	if err := row.Scan(&c.ID, &c.UserID, &c.FolderID, &c.Filename, &c.ContentType, &c.SizeBytes,
		&c.StorageRel, &c.TokenHash, &c.ExpiresAt, &c.RetainUntil, &c.IsPermanent,
		&c.DownloadCount, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return err
	}
	c.Expired = !c.IsPermanent && time.Now().After(c.ExpiresAt)
	return nil
}

// CreateCloudFile 登记云附件。actor 为操作人。
func (s *Store) CreateCloudFile(ctx context.Context, actor int64, c *CloudFile) (*CloudFile, error) {
	err := scanCloudFile(s.pool.QueryRow(ctx, `
		INSERT INTO cloud_files (user_id, folder_id, filename, content_type, size_bytes, storage_rel, token_hash,
		        expires_at, retain_until, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING `+cloudFileColumns,
		c.UserID, c.FolderID, c.Filename, c.ContentType, c.SizeBytes, c.StorageRel, c.TokenHash,
		c.ExpiresAt, c.RetainUntil, actor), c)
	if err != nil {
		return nil, translateErr(err)
	}
	return c, nil
}

// GetCloudFileByToken 按下载令牌查询云附件(校验未删除)。
func (s *Store) CreateCloudFileWithinQuota(ctx context.Context, actor, quota int64, c *CloudFile) (*CloudFile, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var locked int64
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 AND NOT is_deleted FOR UPDATE`, c.UserID).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if c.FolderID != nil {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cloud_folders WHERE id = $1 AND user_id = $2 AND NOT is_deleted)`, *c.FolderID, c.UserID).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, ErrNotFound
		}
	}
	if quota > 0 {
		var used int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(size_bytes), 0) FROM cloud_files WHERE user_id = $1 AND NOT is_deleted AND (is_permanent OR COALESCE(retain_until, expires_at) > now())`, c.UserID).Scan(&used); err != nil {
			return nil, err
		}
		if c.SizeBytes > quota-used {
			return nil, ErrQuotaExceeded
		}
	}
	if err := scanCloudFile(tx.QueryRow(ctx, `
		INSERT INTO cloud_files (user_id, folder_id, filename, content_type, size_bytes, storage_rel, token_hash,
		        expires_at, retain_until, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING `+cloudFileColumns,
		c.UserID, c.FolderID, c.Filename, c.ContentType, c.SizeBytes, c.StorageRel, c.TokenHash,
		c.ExpiresAt, c.RetainUntil, actor), c); err != nil {
		return nil, translateErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Store) GetCloudFileByToken(ctx context.Context, tokenHash string) (*CloudFile, error) {
	c := &CloudFile{}
	err := scanCloudFile(s.pool.QueryRow(ctx, `
		SELECT `+cloudFileColumns+`
		FROM cloud_files WHERE token_hash = $1 AND NOT is_deleted`, tokenHash), c)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// DeleteCloudFile 软删除云附件并返回存储相对路径(供物理删除)。actor 为操作人。
func (s *Store) DeleteCloudFile(ctx context.Context, actor, userID, id int64) (string, error) {
	var rel string
	err := s.pool.QueryRow(ctx, `
		UPDATE cloud_files SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		RETURNING storage_rel`, id, userID, actor).Scan(&rel)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return rel, translateErr(err)
}

// ListCloudFiles 返回用户仍保留在服务器上的云文件(含链接已过期、但处于可取回期的文件),
// 按创建时间倒序。云文件页与写信「邮箱空间」选择器共用。
// folderID=nil 表示根目录;folderID 为任意值时仅列出该文件夹内文件。
func (s *Store) ListCloudFiles(ctx context.Context, userID int64, folderID *int64) ([]CloudFile, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+cloudFileColumns+`
		FROM cloud_files
		WHERE user_id = $1 AND NOT is_deleted
		  AND folder_id IS NOT DISTINCT FROM $2
		  AND (is_permanent OR COALESCE(retain_until, expires_at) > now())
		ORDER BY created_at DESC, id DESC`, userID, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CloudFile{}
	for rows.Next() {
		var c CloudFile
		if err := scanCloudFile(rows, &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RenameCloudFile 重命名云文件(仅改展示名,不动底层存储)。actor 为操作人。
func (s *Store) RenameCloudFile(ctx context.Context, actor, userID, id int64, name string) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE cloud_files SET filename = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, name, actor)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetCloudPermanent 设置/取消长期保留。actor 为操作人。
func (s *Store) SetCloudPermanent(ctx context.Context, actor, userID, id int64, permanent bool) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE cloud_files SET is_permanent = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, permanent, actor)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RenewCloudFile 过期取回:把链接有效期重置为 now+ttl,保留期重置为新有效期+grace。
// 仅当文件仍在保留期内(或长期保留)时允许;已被清理的文件返回 ErrNotFound。actor 为操作人。
func (s *Store) RenewCloudFile(ctx context.Context, actor, userID, id int64, ttl, grace time.Duration) (*CloudFile, error) {
	now := time.Now()
	c := &CloudFile{}
	expires := now.Add(ttl)
	retain := expires.Add(grace)
	err := scanCloudFile(s.pool.QueryRow(ctx, `
		UPDATE cloud_files SET expires_at = $3, retain_until = $4, updated_by = $5, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		  AND (is_permanent OR COALESCE(retain_until, expires_at) > now())
		RETURNING `+cloudFileColumns, id, userID, expires, retain, actor), c)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, translateErr(err)
	}
	return c, nil
}

// CloudUsage 返回用户云空间已用字节与文件数(仅统计仍保留的文件)。
func (s *Store) CloudUsage(ctx context.Context, userID int64) (used, count int64, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT COALESCE(sum(size_bytes), 0), count(*)
		FROM cloud_files
		WHERE user_id = $1 AND NOT is_deleted
		  AND (is_permanent OR COALESCE(retain_until, expires_at) > now())`, userID).Scan(&used, &count)
	return
}

// GetCloudFile 按 ID 查询本人云附件(发信时作为附件读取)。
func (s *Store) GetCloudFile(ctx context.Context, userID, id int64) (*CloudFile, error) {
	c := &CloudFile{}
	err := scanCloudFile(s.pool.QueryRow(ctx, `
		SELECT `+cloudFileColumns+`
		FROM cloud_files WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID), c)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// ListExpiredCloudFiles 返回已过保留期的云附件(定时清理用,单批上限 200)。
// 长期保留的文件不参与清理;未记录 retain_until 的旧数据回落按 expires_at 判定。
func (s *Store) ListExpiredCloudFiles(ctx context.Context, now time.Time, limit int) ([]CloudFile, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+cloudFileColumns+`
		FROM cloud_files
		WHERE NOT is_deleted AND NOT is_permanent AND COALESCE(retain_until, expires_at) < $1
		ORDER BY COALESCE(retain_until, expires_at) LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CloudFile
	for rows.Next() {
		var c CloudFile
		if err := scanCloudFile(rows, &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// IncrementCloudDownload 累计云附件下载次数(系统自动行为,操作人 0)。
func (s *Store) IncrementCloudDownload(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE cloud_files SET download_count = download_count + 1, updated_by = 0, updated_at = now()
		 WHERE id = $1 AND NOT is_deleted`, id)
	return err
}

// CloudFolder 是云文件文件夹。
type CloudFolder struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"-"`
	ParentID  *int64    `json:"parent_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

const cloudFolderColumns = `id, user_id, parent_id, name, created_at, updated_at`

func scanCloudFolder(row interface{ Scan(...any) error }, f *CloudFolder) error {
	return row.Scan(&f.ID, &f.UserID, &f.ParentID, &f.Name, &f.CreatedAt, &f.UpdatedAt)
}

// ListCloudFolders 列出某用户指定父目录下的文件夹。parentID=nil 表示根目录。
func (s *Store) ListCloudFolders(ctx context.Context, userID int64, parentID *int64) ([]CloudFolder, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+cloudFolderColumns+`
		FROM cloud_folders
		WHERE user_id = $1 AND NOT is_deleted AND parent_id IS NOT DISTINCT FROM $2
		ORDER BY name`, userID, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CloudFolder{}
	for rows.Next() {
		var f CloudFolder
		if err := scanCloudFolder(rows, &f); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// CreateCloudFolder 新建文件夹。
func (s *Store) CreateCloudFolder(ctx context.Context, actor, userID int64, parentID *int64, name string) (*CloudFolder, error) {
	f := &CloudFolder{}
	err := scanCloudFolder(s.pool.QueryRow(ctx, `
		INSERT INTO cloud_folders (user_id, parent_id, name, created_by, updated_by)
		SELECT $1, $2, $3, $4, $4
		WHERE $2::bigint IS NULL OR EXISTS (SELECT 1 FROM cloud_folders WHERE id = $2 AND user_id = $1 AND NOT is_deleted)
		RETURNING `+cloudFolderColumns,
		userID, parentID, name, actor), f)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, translateErr(err)
	}
	return f, nil
}

// RenameCloudFolder 重命名文件夹。
func (s *Store) RenameCloudFolder(ctx context.Context, actor, userID, id int64, name string) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE cloud_folders SET name = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, name, actor)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteCloudFolder 删除空文件夹(仅当其中无文件且无子文件夹)。
func (s *Store) DeleteCloudFolder(ctx context.Context, actor, userID, id int64) error {
	var blocked bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM cloud_files WHERE folder_id = $1 AND user_id = $2 AND NOT is_deleted
			UNION ALL
			SELECT 1 FROM cloud_folders WHERE parent_id = $1 AND user_id = $2 AND NOT is_deleted
		)`, id, userID).Scan(&blocked)
	if err != nil {
		return err
	}
	if blocked {
		return errors.New("文件夹不为空")
	}
	res, err := s.pool.Exec(ctx, `
		UPDATE cloud_folders SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, actor)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MoveCloudFile 移动文件到指定文件夹(folderID=nil 表示移回根目录)。
func (s *Store) MoveCloudFile(ctx context.Context, actor, userID, fileID int64, folderID *int64) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE cloud_files SET folder_id = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		  AND ($3::bigint IS NULL OR EXISTS (SELECT 1 FROM cloud_folders WHERE id = $3 AND user_id = $2 AND NOT is_deleted))`, fileID, userID, folderID, actor)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
