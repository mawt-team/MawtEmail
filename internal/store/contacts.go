package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Contact 是用户通讯录中的一个联系人。
type Contact struct {
	ID        int64      `json:"id"`
	UserID    int64      `json:"-"`
	Email     string     `json:"email"`
	Name      string     `json:"name"`
	Phone     string     `json:"phone"`
	Company   string     `json:"company"`
	Note      string     `json:"note"`
	Birthday  *time.Time `json:"birthday"` // 生日(日期,0 点时刻)
	Starred   bool       `json:"starred"`  // 星标(常用联系人)
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// ContactInput 是联系人写入数据(创建/更新/导入共用)。
type ContactInput struct {
	Email    string
	Name     string
	Phone    string
	Company  string
	Note     string
	Birthday *time.Time
}

// contactColumns 是联系人查询列(含扩展字段),与 scanContact 对应。
const contactColumns = `id, user_id, email, name, phone, company, note, birthday, starred, created_at, updated_at`

// scanContact 从行扫描出一个联系人。
func scanContact(row interface{ Scan(...any) error }, c *Contact) error {
	return row.Scan(&c.ID, &c.UserID, &c.Email, &c.Name, &c.Phone, &c.Company, &c.Note,
		&c.Birthday, &c.Starred, &c.CreatedAt, &c.UpdatedAt)
}

// CreateContact 添加联系人(同邮箱幂等更新;软删后重建为新行)。actor 为操作人。
func (s *Store) CreateContact(ctx context.Context, actor, userID int64, in ContactInput) (*Contact, error) {
	c := &Contact{
		UserID:   userID,
		Email:    strings.ToLower(strings.TrimSpace(in.Email)),
		Name:     in.Name,
		Phone:    in.Phone,
		Company:  in.Company,
		Note:     in.Note,
		Birthday: in.Birthday,
	}
	err := scanContact(s.pool.QueryRow(ctx, `
		INSERT INTO contacts (user_id, email, name, phone, company, note, birthday, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT (user_id, email) WHERE NOT is_deleted
		DO UPDATE SET name = EXCLUDED.name, phone = EXCLUDED.phone, company = EXCLUDED.company,
		              note = EXCLUDED.note, birthday = EXCLUDED.birthday, updated_by = EXCLUDED.updated_by, updated_at = now()
		RETURNING `+contactColumns,
		c.UserID, c.Email, c.Name, c.Phone, c.Company, c.Note, c.Birthday, actor), c)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// CreateContactAt 以指定 ID 创建联系人(CardDAV PUT 语义:在客户端指定的 URL 处创建)。
// 若该 ID 上存在已软删的行则复活并覆盖;创建后同步序列最大值。actor 为操作人。
func (s *Store) CreateContactAt(ctx context.Context, actor, userID, id int64, in ContactInput) (*Contact, error) {
	c := &Contact{
		UserID:   userID,
		Email:    strings.ToLower(strings.TrimSpace(in.Email)),
		Name:     in.Name,
		Phone:    in.Phone,
		Company:  in.Company,
		Note:     in.Note,
		Birthday: in.Birthday,
	}
	err := scanContact(s.pool.QueryRow(ctx, `
		INSERT INTO contacts (id, user_id, email, name, phone, company, note, birthday, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		ON CONFLICT (id) DO UPDATE
		SET user_id = EXCLUDED.user_id, email = EXCLUDED.email, name = EXCLUDED.name,
		 phone = EXCLUDED.phone, company = EXCLUDED.company, note = EXCLUDED.note, birthday = EXCLUDED.birthday,
		 is_deleted = FALSE, deleted_by = 0, deleted_at = NULL,
		 updated_by = EXCLUDED.updated_by, updated_at = now()
		WHERE contacts.is_deleted
		RETURNING `+contactColumns,
		id, c.UserID, c.Email, c.Name, c.Phone, c.Company, c.Note, c.Birthday, actor), c)
	if errors.Is(err, pgx.ErrNoRows) {
		// 冲突行未被软删(属于任何用户的存活行):不可覆盖
		return nil, ErrConflict
	}
	if err != nil {
		return nil, translateErr(err)
	}
	if _, err := s.pool.Exec(ctx,
		`SELECT setval(pg_get_serial_sequence('contacts', 'id'), (SELECT MAX(id) FROM contacts))`); err != nil {
		return nil, err
	}
	return c, nil
}

// UpdateContact 更新联系人信息。actor 为操作人。
func (s *Store) UpdateContact(ctx context.Context, actor, userID, id int64, in ContactInput) (*Contact, error) {
	c := &Contact{
		UserID:   userID,
		Email:    strings.ToLower(strings.TrimSpace(in.Email)),
		Name:     in.Name,
		Phone:    in.Phone,
		Company:  in.Company,
		Note:     in.Note,
		Birthday: in.Birthday,
	}
	err := scanContact(s.pool.QueryRow(ctx, `
		UPDATE contacts SET email = $3, name = $4, phone = $5, company = $6, note = $7, birthday = $8,
		       updated_by = $9, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND NOT is_deleted
		RETURNING `+contactColumns,
		id, userID, c.Email, c.Name, c.Phone, c.Company, c.Note, c.Birthday, actor), c)
	if err != nil {
		return nil, translateErr(err)
	}
	return c, nil
}

// DeleteContact 软删除联系人。actor 为操作人。
func (s *Store) DeleteContact(ctx context.Context, actor, userID, id int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE contacts SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		 updated_by = $3, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetContactStarred 设置/取消星标(常用联系人)。actor 为操作人。
func (s *Store) SetContactStarred(ctx context.Context, actor, userID, id int64, starred bool) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE contacts SET starred = $3, updated_by = $4, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, id, userID, starred, actor)
	if err != nil {
		return translateErr(err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// HasStarredContact 判定发件地址是否为用户的星标联系人(整理「自动筛选重要邮件」用),
// 地址大小写不敏感;查询失败按未命中处理(不阻断投递主流程)。
func (s *Store) HasStarredContact(ctx context.Context, userID int64, email string) bool {
	if email == "" {
		return false
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM contacts
			WHERE user_id = $1 AND starred AND NOT is_deleted AND lower(email) = lower($2)
		)`, userID, email).Scan(&exists); err != nil {
		return false
	}
	return exists
}

// DeleteContacts 批量软删除联系人,返回实际删除数。actor 为操作人。
func (s *Store) DeleteContacts(ctx context.Context, actor, userID int64, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res, err := s.pool.Exec(ctx,
		`UPDATE contacts SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		 updated_by = $3, updated_at = now()
		 WHERE user_id = $2 AND id = ANY($1) AND NOT is_deleted`, ids, userID, actor)
	if err != nil {
		return 0, translateErr(err)
	}
	return res.RowsAffected(), nil
}

// ListContacts 分页返回用户的通讯录(星标置顶)。
func (s *Store) ListContacts(ctx context.Context, userID int64, page, size int) ([]Contact, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+contactColumns+`
		FROM contacts WHERE user_id = $1 AND NOT is_deleted
		ORDER BY starred DESC, name, email
		LIMIT $2 OFFSET $3`, userID, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Contact{} // 空结果返回空数组而非 null
	for rows.Next() {
		var c Contact
		if err := scanContact(rows, &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SuggestContacts 按邮箱/姓名前缀建议联系人(写信自动补全)。
func (s *Store) SuggestContacts(ctx context.Context, userID int64, q string, limit int) ([]Contact, error) {
	if limit < 1 || limit > 20 {
		limit = 10
	}
	q = strings.ToLower(strings.TrimSpace(q))
	// 无查询词(如收件人输入 @ 触发)时返回最近往来的联系人,便于直接选人
	cond := ""
	limitPh := "$2"
	args := []any{userID}
	if q != "" {
		cond = " AND (c.email ILIKE $2 OR c.name ILIKE $2)"
		args = append(args, q+"%")
		limitPh = "$3"
	}
	args = append(args, limit)
	rows, err := s.pool.Query(ctx, `
		SELECT `+contactColumns+`
		FROM contacts c
		LEFT JOIN (
			SELECT lower(from_address) AS addr, count(*) AS n, max(date) AS last
			FROM mail_messages
			WHERE user_id = $1 AND NOT is_deleted AND folder IN ('inbox', 'sent')
			GROUP BY lower(from_address)
		) m ON m.addr = lower(c.email)
		WHERE c.user_id = $1 AND NOT c.is_deleted`+cond+`
		ORDER BY COALESCE(m.n, 0) DESC, COALESCE(m.last, c.updated_at) DESC
		LIMIT `+limitPh, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Contact{} // 空结果返回空数组而非 null
	for rows.Next() {
		var c Contact
		if err := scanContact(rows, &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
