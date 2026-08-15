package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// MailList 是一个邮件组:向 address 投递的邮件分发给全部成员。
type MailList struct {
	ID                   int64     `json:"id"`
	DomainID             int64     `json:"domain_id"`
	Address              string    `json:"address"`
	OwnerID              int64     `json:"owner_id"`     // 群主(users.id;0=管理员创建)
	Name                 string    `json:"name"`         // 群显示名(缺省取地址 local part)
	GroupName            string    `json:"group_name"`   // 归属的联系人分组名(空=未分组)
	Announcement         string    `json:"announcement"` // 群公告(群主维护)
	JoinApprovalRequired bool      `json:"join_approval_required"`
	RenameByManagerOnly  bool      `json:"rename_by_manager_only"` // 仅群主/群管理员可修改群名
	MemberCount          int64     `json:"member_count"` // 有效成员数(仅列表查询填充)
	IsActive             bool      `json:"is_active"`
	CreatedAt            time.Time `json:"created_at"`
	// 以下为当前用户的本群个性化设置(仅 ListMyMailLists 填充)
	Note         string `json:"note"`          // 群聊备注(仅自己可见)
	Nickname     string `json:"nickname"`      // 我在本群的昵称
	Mute         bool   `json:"mute"`          // 消息免打扰
	Pinned       bool   `json:"pinned"`        // 置顶聊天
	ShowNickname bool   `json:"show_nickname"` // 显示群成员昵称
	Hidden       bool   `json:"hidden"`        // 删除群聊(本地隐藏)
}

// ListMember 是邮件组的一个成员。
type ListMember struct {
	ID       int64  `json:"id"`
	ListID   int64  `json:"list_id"`
	Address  string `json:"address"`
	Nickname string `json:"nickname"` // 成员在群内的昵称(未设置时为空,前端回退显示地址)
	Avatar   string `json:"avatar"`   // 本地成员头像(data URL;外部成员为空)
	Role     string `json:"role"`     // owner / admin / member
}

// ListSettings 是当前用户对某个邮件群的个性化设置(对标微信群聊设置)。
type ListSettings struct {
	ListID       int64  `json:"list_id"`
	UserID       int64  `json:"user_id"`
	Note         string `json:"note"`
	Nickname     string `json:"nickname"`
	Mute         bool   `json:"mute"`
	Pinned       bool   `json:"pinned"`
	ShowNickname bool   `json:"show_nickname"`
	Hidden       bool   `json:"hidden"`
}

// Mention 是邮件群 @成员提醒(铃铛展示)。
type Mention struct {
	ID          int64      `json:"id"`
	ListID      int64      `json:"list_id"`
	ListAddress string     `json:"list_address"` // 群地址(JOIN 填充)
	ListName    string     `json:"list_name"`    // 群显示名(JOIN 填充)
	FromAddress string     `json:"from_address"`
	Subject     string     `json:"subject"`
	ReadAt      *time.Time `json:"read_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// JoinRequest 是邮件群加入申请(客户端「加入邮件群」→群主审批)。
type JoinRequest struct {
	ID         int64      `json:"id"`
	ListID     int64      `json:"list_id"`
	UserID     int64      `json:"user_id"` // 申请人(users.id;0=外部邮箱)
	Email      string     `json:"email"`
	Name       string     `json:"name"`
	Reason     string     `json:"reason"`
	Status     string     `json:"status"` // pending / approved / rejected
	ReviewedBy int64      `json:"reviewed_by"`
	ReviewedAt *time.Time `json:"reviewed_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// CreateMailList 创建邮件组。actor 为操作人。
func (s *Store) CreateMailList(ctx context.Context, actor int64, l *MailList) (*MailList, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_lists (domain_id, address, owner_id, name, group_name, is_active, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
		RETURNING id, domain_id, address, owner_id, name, group_name, announcement, join_approval_required, rename_by_manager_only, is_active, created_at`,
		l.DomainID, strings.ToLower(l.Address), l.OwnerID, l.Name, l.GroupName, l.IsActive, actor,
	).Scan(&l.ID, &l.DomainID, &l.Address, &l.OwnerID, &l.Name, &l.GroupName, &l.Announcement, &l.JoinApprovalRequired, &l.RenameByManagerOnly, &l.IsActive, &l.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return l, nil
}

// UpdateMailListMeta 修改邮件群名称与公告(群主权限由 API 层校验)。actor 为操作人。
func (s *Store) UpdateMailListMeta(ctx context.Context, actor, id int64, name, announcement string) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_lists SET name = $2, announcement = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, id, name, announcement, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetMailListByAddress 按完整地址查询邮件组(不区分大小写)。
func (s *Store) GetMailListByAddress(ctx context.Context, addr string) (*MailList, error) {
	l := &MailList{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, domain_id, address, owner_id, name, announcement, join_approval_required, rename_by_manager_only, is_active, created_at
		FROM mail_lists WHERE address = $1 AND is_active AND NOT is_deleted`, strings.ToLower(addr)).
		Scan(&l.ID, &l.DomainID, &l.Address, &l.OwnerID, &l.Name, &l.Announcement, &l.JoinApprovalRequired, &l.RenameByManagerOnly, &l.IsActive, &l.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

// GetMailListByID 按 ID 查询邮件组(域范围校验用)。
func (s *Store) GetMailListByID(ctx context.Context, id int64) (*MailList, error) {
	l := &MailList{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, domain_id, address, owner_id, name, group_name, announcement, join_approval_required, rename_by_manager_only, is_active, created_at
		FROM mail_lists WHERE id = $1 AND NOT is_deleted`, id).
		Scan(&l.ID, &l.DomainID, &l.Address, &l.OwnerID, &l.Name, &l.GroupName, &l.Announcement, &l.JoinApprovalRequired, &l.RenameByManagerOnly, &l.IsActive, &l.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

// ListMailListsByDomain 返回指定域下全部邮件组。
func (s *Store) ListMailListsByDomain(ctx context.Context, domainID int64) ([]MailList, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, domain_id, address, owner_id, name, group_name, announcement, join_approval_required, rename_by_manager_only, is_active, created_at
		FROM mail_lists WHERE domain_id = $1 AND NOT is_deleted ORDER BY address`, domainID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []MailList{} // 空结果返回空数组而非 null
	for rows.Next() {
		var l MailList
		if err := rows.Scan(&l.ID, &l.DomainID, &l.Address, &l.OwnerID, &l.Name, &l.GroupName, &l.Announcement, &l.JoinApprovalRequired, &l.RenameByManagerOnly, &l.IsActive, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) ListMailListsByDomainPaged(ctx context.Context, domainID int64, page, size int) ([]MailList, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM mail_lists WHERE domain_id = $1 AND NOT is_deleted`, domainID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, domain_id, address, owner_id, name, group_name, announcement, join_approval_required, rename_by_manager_only, is_active, created_at
		FROM mail_lists WHERE domain_id = $1 AND NOT is_deleted
		ORDER BY address LIMIT $2 OFFSET $3`, domainID, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []MailList{}
	for rows.Next() {
		var l MailList
		if err := rows.Scan(&l.ID, &l.DomainID, &l.Address, &l.OwnerID, &l.Name, &l.GroupName, &l.Announcement, &l.JoinApprovalRequired, &l.RenameByManagerOnly, &l.IsActive, &l.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

// DeleteMailList 软删除邮件组,并级联软删成员。actor 为操作人。
func (s *Store) DeleteMailList(ctx context.Context, actor, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`UPDATE mail_list_members SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE list_id = $1 AND NOT is_deleted`, id, actor); err != nil {
		return err
	}
	res, err := tx.Exec(ctx,
		`UPDATE mail_lists SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE id = $1 AND NOT is_deleted`, id, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

// AddListMember 向邮件组添加成员(同组同地址幂等),并原子校验群主账户的成员上限。
func (s *Store) AddListMember(ctx context.Context, actor, listID int64, address string) error {
	address = strings.ToLower(strings.TrimSpace(address))
	if address == "" {
		return fmt.Errorf("成员地址不能为空")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := addListMemberTx(ctx, tx, actor, listID, address); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func addListMemberTx(ctx context.Context, tx pgx.Tx, actor, listID int64, address string) error {
	var ownerID int64
	if err := tx.QueryRow(ctx, `SELECT owner_id FROM mail_lists WHERE id = $1 AND NOT is_deleted FOR UPDATE`, listID).Scan(&ownerID); err != nil {
		return translateErr(err)
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_list_members WHERE list_id = $1 AND address = $2 AND NOT is_deleted)`, listID, address).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	limit := 100
	if ownerID > 0 {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max_mail_list_members, 100) FROM users WHERE id = $1 AND NOT is_deleted`, ownerID).Scan(&limit); err != nil {
			return translateErr(err)
		}
	}
	if limit > 0 {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM mail_list_members WHERE list_id = $1 AND NOT is_deleted`, listID).Scan(&count); err != nil {
			return err
		}
		if count >= limit {
			return ErrMailListMemberLimit
		}
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO mail_list_members (list_id, address, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (list_id, address) WHERE NOT is_deleted DO NOTHING`, listID, address, actor)
	return err
}

// DeleteListMember 软删除邮件组成员。actor 为操作人。
func (s *Store) DeleteListMember(ctx context.Context, actor, memberID int64) error {
	res, err := s.pool.Exec(ctx,
		`UPDATE mail_list_members SET is_deleted = TRUE, deleted_by = $2, deleted_at = now(),
		 updated_by = $2, updated_at = now() WHERE id = $1 AND NOT is_deleted`, memberID, actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetListMemberByID 按 ID 查询邮件组成员(域范围校验用)。
func (s *Store) GetListMemberByID(ctx context.Context, id int64) (*ListMember, error) {
	m := &ListMember{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, list_id, address, role FROM mail_list_members WHERE id = $1 AND NOT is_deleted`, id).
		Scan(&m.ID, &m.ListID, &m.Address, &m.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Store) SetListMemberRole(ctx context.Context, actor, memberID int64, role string) error {
	if role != "owner" && role != "admin" && role != "member" {
		return ErrConflict
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE mail_list_members SET role = $1, updated_by = $2, updated_at = now()
		WHERE id = $3 AND role <> 'owner' AND NOT is_deleted`, role, actor, memberID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetListJoinApproval(ctx context.Context, actor, listID int64, required bool) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE mail_lists SET join_approval_required = $1, updated_by = $2, updated_at = now()
		WHERE id = $3 AND NOT is_deleted`, required, actor, listID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetListRenamePolicy 修改「仅群主/群管理员可改群名」开关。actor 为操作人。
func (s *Store) SetListRenamePolicy(ctx context.Context, actor, listID int64, onlyManagers bool) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE mail_lists SET rename_by_manager_only = $1, updated_by = $2, updated_at = now()
		WHERE id = $3 AND NOT is_deleted`, onlyManagers, actor, listID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrMailListTransfer 群主转让失败(目标不合法/非本地用户)。
var ErrMailListTransfer = errors.New("群主转让目标不合法")

// TransferMailListOwner 群主转让:目标必须为群内成员且对应本站用户;
// 转让后新群主成员角色置为 owner,原群主成员角色降为 admin。actor 为操作人(原群主)。
func (s *Store) TransferMailListOwner(ctx context.Context, actor, listID, memberID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 校验目标成员属于本群且非群主
	var address string
	if err := tx.QueryRow(ctx, `
		SELECT address FROM mail_list_members
		WHERE id = $1 AND list_id = $2 AND role <> 'owner' AND NOT is_deleted FOR UPDATE`,
		memberID, listID).Scan(&address); err != nil {
		return translateErr(err)
	}
	// 目标必须是本站用户(外部邮箱无账号,不能成为群主)
	var newOwnerID int64
	if err := tx.QueryRow(ctx, `
		SELECT u.id FROM users u
		JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
		WHERE lower(u.local_part || '@' || d.name) = lower($1) AND NOT u.is_deleted`,
		address).Scan(&newOwnerID); err != nil {
		return ErrMailListTransfer
	}
	// 更新群主并交换成员角色
	tag, err := tx.Exec(ctx, `
		UPDATE mail_lists SET owner_id = $2, updated_by = $3, updated_at = now()
		WHERE id = $1 AND owner_id = $3 AND NOT is_deleted`, listID, newOwnerID, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMailListTransfer
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mail_list_members SET role = 'admin', updated_by = $3, updated_at = now()
		WHERE list_id = $1 AND role = 'owner' AND NOT is_deleted`, listID, actor); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mail_list_members SET role = 'owner', updated_by = $3, updated_at = now()
		WHERE id = $2 AND list_id = $1 AND NOT is_deleted`, listID, memberID, actor); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SetListAdmins 批量设置群管理员:指定成员置为 admin(owner 除外),其余 admin 降为 member。
// actor 为操作人(群主)。
func (s *Store) SetListAdmins(ctx context.Context, actor, listID int64, memberIDs []int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 全部非选中 admin 降级为 member
	if _, err := tx.Exec(ctx, `
		UPDATE mail_list_members SET role = 'member', updated_by = $3, updated_at = now()
		WHERE list_id = $1 AND role = 'admin'
		  AND (NOT id = ANY($2) OR $2 IS NULL) AND NOT is_deleted`,
		listID, memberIDs, actor); err != nil {
		return err
	}
	// 选中成员升为 admin(owner 不动)
	if len(memberIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE mail_list_members SET role = 'admin', updated_by = $3, updated_at = now()
			WHERE list_id = $1 AND id = ANY($2) AND role = 'member' AND NOT is_deleted`,
			listID, memberIDs, actor); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) IsListManager(ctx context.Context, listID, userID int64) (bool, error) {
	var manager bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM mail_lists l
			WHERE l.id = $1 AND l.owner_id = $2 AND NOT l.is_deleted
			UNION ALL
			SELECT 1 FROM mail_list_members m
			JOIN users u ON u.id = $2 AND NOT u.is_deleted
			JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
			WHERE m.list_id = $1 AND lower(m.address) = lower(u.local_part || '@' || d.name)
			  AND m.role IN ('owner', 'admin') AND NOT m.is_deleted
		)`, listID, userID).Scan(&manager)
	return manager, err
}

// ListListMembers 返回邮件组的全部成员,并附上各成员在本群设置的昵称
// (昵称存于 mail_list_settings.nickname,按 user 维度;外部成员/未设置昵称时为空)。
func (s *Store) ListListMembers(ctx context.Context, listID int64) ([]ListMember, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.list_id, m.address, m.role,
		       COALESCE(s.nickname, '') AS nickname,
		       COALESCE(p.avatar, '') AS avatar
		FROM mail_list_members m
		LEFT JOIN users u ON NOT u.is_deleted
		       AND m.address = u.local_part || '@' || (SELECT d.name FROM domains d WHERE d.id = u.domain_id AND NOT d.is_deleted)
		LEFT JOIN mail_list_settings s ON s.list_id = m.list_id AND s.user_id = u.id AND NOT s.is_deleted
		LEFT JOIN user_prefs p ON p.user_id = u.id AND NOT p.is_deleted
		WHERE m.list_id = $1 AND NOT m.is_deleted
		ORDER BY m.address`, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ListMember{} // 空结果返回空数组而非 null
	for rows.Next() {
		var m ListMember
		if err := rows.Scan(&m.ID, &m.ListID, &m.Address, &m.Role, &m.Nickname, &m.Avatar); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ─── 客户端「创建/加入邮件群」(对标网易邮箱大师) ───

// GetUserEmail 返回用户的完整邮箱地址(local_part@domain)。
func (s *Store) GetUserEmail(ctx context.Context, userID int64) (string, error) {
	var local, domainName string
	err := s.pool.QueryRow(ctx, `
		SELECT u.local_part, d.name
		FROM users u JOIN domains d ON d.id = u.domain_id
		WHERE u.id = $1 AND NOT u.is_deleted AND NOT d.is_deleted`, userID).
		Scan(&local, &domainName)
	if err != nil {
		return "", err
	}
	return local + "@" + domainName, nil
}

// ListMyMailLists 返回用户创建的与已加入的全部邮件组(置顶在前,按最近创建/加入倒序),
// 并附当前用户的个性化设置;hidden(删除群聊)的群不返回。
func (s *Store) ListMyMailLists(ctx context.Context, userID int64, userEmail string) ([]MailList, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT l.id, l.domain_id, l.address, l.owner_id, l.name, l.group_name, l.announcement, l.join_approval_required, l.rename_by_manager_only, l.is_active, l.created_at,
		       (SELECT count(*) FROM mail_list_members m WHERE m.list_id = l.id AND NOT m.is_deleted) AS member_count,
		       COALESCE(s.note, ''), COALESCE(s.nickname, ''), COALESCE(s.mute, FALSE), COALESCE(s.pinned, FALSE),
		       COALESCE(s.show_nickname, FALSE), COALESCE(s.hidden, FALSE)
		FROM mail_lists l
		LEFT JOIN mail_list_members m ON m.list_id = l.id AND m.address = $2 AND NOT m.is_deleted
		LEFT JOIN mail_list_settings s ON s.list_id = l.id AND s.user_id = $1 AND NOT s.is_deleted
		WHERE NOT l.is_deleted AND l.is_active
		  AND (l.owner_id = $1 OR (m.address = $2 AND NOT m.is_deleted))
		  AND COALESCE(s.hidden, FALSE) = FALSE
		ORDER BY COALESCE(s.pinned, FALSE) DESC, l.created_at DESC`, userID, strings.ToLower(userEmail))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []MailList{} // 空结果返回空数组而非 null
	for rows.Next() {
		var l MailList
		if err := rows.Scan(&l.ID, &l.DomainID, &l.Address, &l.OwnerID, &l.Name, &l.GroupName, &l.Announcement, &l.JoinApprovalRequired, &l.RenameByManagerOnly, &l.IsActive, &l.CreatedAt,
			&l.MemberCount, &l.Note, &l.Nickname, &l.Mute, &l.Pinned, &l.ShowNickname, &l.Hidden); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetListSettings 返回当前用户对某邮件群的个性化设置(无记录时返回零值)。
func (s *Store) GetListSettings(ctx context.Context, listID, userID int64) (*ListSettings, error) {
	st := &ListSettings{ListID: listID, UserID: userID}
	err := s.pool.QueryRow(ctx, `
		SELECT note, nickname, mute, pinned, show_nickname, hidden FROM mail_list_settings
		WHERE list_id = $1 AND user_id = $2 AND NOT is_deleted`, listID, userID).
		Scan(&st.Note, &st.Nickname, &st.Mute, &st.Pinned, &st.ShowNickname, &st.Hidden)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil // 无设置 = 全默认值
	}
	if err != nil {
		return nil, err
	}
	return st, nil
}

// UpsertListSettings 保存当前用户对某邮件群的个性化设置(存在则更新,不存在则插入)。
// actor 为操作人。
func (s *Store) UpsertListSettings(ctx context.Context, actor, listID, userID int64, st *ListSettings) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mail_list_settings (list_id, user_id, note, nickname, mute, pinned, show_nickname, hidden, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		ON CONFLICT (list_id, user_id) WHERE NOT is_deleted DO UPDATE SET
		    note = $3, nickname = $4, mute = $5, pinned = $6, show_nickname = $7, hidden = $8,
		    updated_by = $9, updated_at = now()`,
		listID, userID, st.Note, st.Nickname, st.Mute, st.Pinned, st.ShowNickname, st.Hidden, actor)
	return err
}

// DeleteListSettings 软删除用户对某邮件群的设置(删除群聊时清理本地状态)。actor 为操作人。
func (s *Store) DeleteListSettings(ctx context.Context, actor, listID, userID int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE mail_list_settings SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE list_id = $1 AND user_id = $2 AND NOT is_deleted`, listID, userID, actor)
	return err
}

// ─── @成员提醒(铃铛) ───

// CreateMention 为被 @ 的本地成员写入一条群提醒。actor 为投递人(0=系统)。
func (s *Store) CreateMention(ctx context.Context, actor, listID, userID int64, from, subject string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mail_list_mentions (list_id, user_id, from_address, subject, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)`, listID, userID, from, subject, actor)
	return err
}

// ListMyMentions 返回当前用户的 @提醒(未读在前,按时间倒序)。
func (s *Store) ListMyMentions(ctx context.Context, userID int64, limit int) ([]Mention, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.list_id, l.address, l.name, m.from_address, m.subject, m.read_at, m.created_at
		FROM mail_list_mentions m
		JOIN mail_lists l ON l.id = m.list_id AND NOT l.is_deleted
		WHERE m.user_id = $1 AND NOT m.is_deleted
		ORDER BY (m.read_at IS NULL) DESC, m.created_at DESC
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Mention{} // 空结果返回空数组而非 null
	for rows.Next() {
		var m Mention
		if err := rows.Scan(&m.ID, &m.ListID, &m.ListAddress, &m.ListName, &m.FromAddress, &m.Subject, &m.ReadAt, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CountUnreadMentions 返回当前用户的未读 @提醒数(铃铛角标)。
func (s *Store) CountUnreadMentions(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM mail_list_mentions
		WHERE user_id = $1 AND read_at IS NULL AND NOT is_deleted`, userID).Scan(&n)
	return n, err
}

// MarkMentionsRead 将指定 @提醒标记为已读(ids 为空时全部标记)。actor 为操作人。
func (s *Store) MarkMentionsRead(ctx context.Context, actor, userID int64, ids []int64) error {
	if len(ids) == 0 {
		_, err := s.pool.Exec(ctx, `
			UPDATE mail_list_mentions SET read_at = now(), updated_by = $2, updated_at = now()
			WHERE user_id = $1 AND read_at IS NULL AND NOT is_deleted`, userID, actor)
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE mail_list_mentions SET read_at = now(), updated_by = $3, updated_at = now()
		WHERE user_id = $1 AND id = ANY($2) AND read_at IS NULL AND NOT is_deleted`, userID, ids, actor)
	return err
}

// ListMailIDsByGroupAddr 返回当前用户与该邮件群相关的全部邮件 ID(收/发/抄送命中群地址),
// 用于「清空聊天记录」(移到垃圾箱;已在垃圾箱的跳过)。
func (s *Store) ListMailIDsByGroupAddr(ctx context.Context, userID int64, addr string) ([]MailMessage, error) {
	addr = strings.ToLower(addr)
	rows, err := s.pool.Query(ctx, `
		SELECT id, maildir_rel, size_bytes, folder FROM mail_messages
		WHERE user_id = $1 AND NOT is_deleted AND folder <> 'trash'
		  AND (from_address ILIKE $2 OR to_addresses ILIKE $2 OR cc_addresses ILIKE $2)
		ORDER BY date DESC`, userID, "%"+addr+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []MailMessage{}
	for rows.Next() {
		var m MailMessage
		if err := rows.Scan(&m.ID, &m.MaildirRel, &m.SizeBytes, &m.Folder); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListMailsByGroupAddr 返回当前用户与邮件群相关的最近邮件，供群聊时间线展示。
// 垃圾箱和草稿不属于有效聊天记录；结果按时间正序返回，便于前端直接渲染。
// 发件人同为群成员时同一邮件会在 sent 与 inbox 各存一份，按 message_id 去重(优先保留 sent 副本)。
func (s *Store) ListMailsByGroupAddr(ctx context.Context, userID int64, addr, query string, limit int) ([]MailMessage, error) {
	if limit < 1 || limit > 100 {
		limit = 100
	}
	addr = strings.ToLower(strings.TrimSpace(addr))
	query = strings.TrimSpace(query)
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, folder, maildir_rel, message_id, in_reply_to, "references", subject, from_address, from_name,
		       to_addresses, cc_addresses, date, size_bytes, is_read, answered, starred, pinned, important, priority,
		       snooze_until, muted, body_text, html_body, note, created_at,
		       receipt_requested, receipt_received, invite_uid, invite_organizer
		FROM (
			SELECT recent.*, ROW_NUMBER() OVER (
				PARTITION BY CASE WHEN message_id = '' THEN 'id:' || id::text ELSE message_id END
				ORDER BY (folder = 'sent') DESC
			) AS rn
			FROM (
				SELECT * FROM mail_messages
				WHERE user_id = $1 AND NOT is_deleted AND folder NOT IN ('trash', 'drafts')
				  AND (from_address ILIKE $2 OR to_addresses ILIKE $2 OR cc_addresses ILIKE $2)
				  AND ($3 = '' OR from_address ILIKE $4 OR from_name ILIKE $4 OR subject ILIKE $4 OR body_text ILIKE $4 OR attachment_names ILIKE $4)
				ORDER BY date DESC
				LIMIT $5
			) recent
		) deduped
		WHERE rn = 1
		ORDER BY date ASC`, userID, "%"+addr+"%", query, "%"+query+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []MailMessage{}
	for rows.Next() {
		m, err := scanMail(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListMailAttachmentNames 批量返回群消息附件文件名(| 分隔索引拆为数组)。
func (s *Store) ListMailAttachmentNames(ctx context.Context, userID int64, ids []int64) (map[int64][]string, error) {
	out := make(map[int64][]string)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, attachment_names FROM mail_messages
		WHERE user_id = $1 AND id = ANY($2) AND NOT is_deleted`, userID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var names string
		if err := rows.Scan(&id, &names); err != nil {
			return nil, err
		}
		for _, name := range strings.Split(names, "|") {
			if name = strings.TrimSpace(name); name != "" {
				out[id] = append(out[id], name)
			}
		}
	}
	return out, rows.Err()
}

// CountListMembers 返回邮件组有效成员数。
func (s *Store) CountListMembers(ctx context.Context, listID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM mail_list_members WHERE list_id = $1 AND NOT is_deleted`, listID).Scan(&n)
	return n, err
}

// IsListMember 判断地址是否为邮件组有效成员。
func (s *Store) IsListMember(ctx context.Context, listID int64, address string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM mail_list_members
		WHERE list_id = $1 AND address = $2 AND NOT is_deleted)`,
		listID, strings.ToLower(strings.TrimSpace(address))).Scan(&ok)
	return ok, err
}

// CreateJoinRequest 提交邮件群加入申请。同一组同一邮箱已有待审申请时返回 ErrConflict。
func (s *Store) CreateJoinRequest(ctx context.Context, actor, userID, listID int64, email, name, reason string) (*JoinRequest, error) {
	j := &JoinRequest{ListID: listID, UserID: userID, Email: email, Name: name, Reason: reason}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mail_list_join_requests (list_id, user_id, email, name, reason, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
		RETURNING id, list_id, user_id, email, name, reason, status, reviewed_by, reviewed_at, created_at`,
		listID, userID, strings.ToLower(strings.TrimSpace(email)), name, reason, actor,
	).Scan(&j.ID, &j.ListID, &j.UserID, &j.Email, &j.Name, &j.Reason, &j.Status, &j.ReviewedBy, &j.ReviewedAt, &j.CreatedAt)
	if err != nil {
		return nil, translateErr(err)
	}
	return j, nil
}

// ListJoinRequests 仅返回待审批申请；已处理记录保留审计但不再堆积于群详情。
func (s *Store) ListJoinRequests(ctx context.Context, listID int64) ([]JoinRequest, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, list_id, user_id, email, name, reason, status, reviewed_by, reviewed_at, created_at
		FROM mail_list_join_requests
		WHERE list_id = $1 AND status = 'pending' AND NOT is_deleted
		ORDER BY created_at DESC`, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []JoinRequest{} // 空结果返回空数组而非 null
	for rows.Next() {
		var j JoinRequest
		if err := rows.Scan(&j.ID, &j.ListID, &j.UserID, &j.Email, &j.Name, &j.Reason, &j.Status, &j.ReviewedBy, &j.ReviewedAt, &j.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// ReviewJoinRequest 审批加入申请:通过则把申请人加入成员,并更新申请状态。actor 为审批人。
// 申请已审批过时返回 ErrConflict。
func (s *Store) ReviewJoinRequest(ctx context.Context, actor, reqID int64, approve bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var j JoinRequest
	err = tx.QueryRow(ctx, `
		SELECT id, list_id, user_id, email, name, reason, status, reviewed_by, reviewed_at, created_at
		FROM mail_list_join_requests WHERE id = $1 AND NOT is_deleted FOR UPDATE`, reqID).
		Scan(&j.ID, &j.ListID, &j.UserID, &j.Email, &j.Name, &j.Reason, &j.Status, &j.ReviewedBy, &j.ReviewedAt, &j.CreatedAt)
	if err != nil {
		return translateErr(err)
	}
	if j.Status != "pending" {
		return ErrConflict // 已审批,禁止重复操作
	}

	status := "rejected"
	if approve {
		status = "approved"
		// 批准即加入成员；复用原子成员上限校验。
		if err := addListMemberTx(ctx, tx, actor, j.ListID, strings.ToLower(strings.TrimSpace(j.Email))); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE mail_list_join_requests SET status = $2, reviewed_by = $3, reviewed_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE id = $1 AND NOT is_deleted`, reqID, status, actor); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RemoveListMemberByAddress 按地址移除邮件组成员(退出群)。actor 为操作人。
func (s *Store) RemoveListMemberByAddress(ctx context.Context, actor, listID int64, address string) error {
	res, err := s.pool.Exec(ctx, `
		UPDATE mail_list_members SET is_deleted = TRUE, deleted_by = $3, deleted_at = now(),
		       updated_by = $3, updated_at = now()
		WHERE list_id = $1 AND address = $2 AND NOT is_deleted`,
		listID, strings.ToLower(strings.TrimSpace(address)), actor)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
