-- ============================================================
-- MawtEmail 鏁版嵁搴撶粨鏋?鍚堝苟瀵煎嚭)
-- 鐢?scripts\export-db.ps1 鑷姩鐢熸垚, 璇峰嬁鎵嬪伐缂栬緫;
-- 鏉冨▉鏉ユ簮: migrations\ 鐩綍(缂栧彿閫掑, 绋嬪簭鍚姩鑷姩鎵ц)銆?
-- 鐢熸垚鏃堕棿: 2026-08-15 01:34:24
-- 鍖呭惈杩佺Щ: 89 涓枃浠?001_init.sql ~ 089_organize_prefs.sql)
--
-- 鍏ㄦ柊閮ㄧ讲鏃舵棤闇€鎵嬪伐鎵ц鏈枃浠? 鏈嶅姟鍚姩浼氳嚜鍔ㄨ縼绉?
-- 浠呯敤浜庡闃?schema 鎴栫绾垮缓搴撳満鏅?
--   psql -U <user> -d mawtemail -f db\schema.sql
-- ============================================================

BEGIN;

-- -------------------------
-- 001_init.sql
-- -------------------------
-- 001_init.sql:鍒濆琛ㄧ粨鏋?鍩熴€佺敤鎴枫€佸埆鍚?

CREATE TABLE domains (
    id               BIGSERIAL PRIMARY KEY,
    name             TEXT NOT NULL UNIQUE,
    is_primary       BOOLEAN NOT NULL DEFAULT FALSE,
    dkim_private_key TEXT NOT NULL DEFAULT '',
    dkim_public_key  TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    domain_id     BIGINT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    local_part    TEXT NOT NULL,
    password_hash BYTEA NOT NULL,
    display_name  TEXT NOT NULL DEFAULT '',
    quota_bytes   BIGINT NOT NULL DEFAULT 1073741824,
    used_bytes    BIGINT NOT NULL DEFAULT 0,
    is_admin      BOOLEAN NOT NULL DEFAULT FALSE,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (domain_id, local_part)
);

CREATE TABLE aliases (
    id             BIGSERIAL PRIMARY KEY,
    domain_id      BIGINT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    local_part     TEXT NOT NULL,
    target_address TEXT NOT NULL,
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (domain_id, local_part)
);

CREATE INDEX idx_users_domain_id ON users(domain_id);
CREATE INDEX idx_aliases_domain_id ON aliases(domain_id);

-- -------------------------
-- 002_outbox.sql
-- -------------------------
-- 002_outbox.sql:澶栧彂閭欢闃熷垪

CREATE TABLE outbox (
    id              BIGSERIAL PRIMARY KEY,
    from_address    TEXT NOT NULL,
    rcpt_address    TEXT NOT NULL,
    data            BYTEA NOT NULL,
    attempts        INT NOT NULL DEFAULT 0,
    max_attempts    INT NOT NULL DEFAULT 6,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    delivered_at    TIMESTAMPTZ
);

CREATE INDEX idx_outbox_next ON outbox(next_attempt_at)
    WHERE delivered_at IS NULL AND attempts < max_attempts;

-- -------------------------
-- 003_mail_index.sql
-- -------------------------
-- 閭欢鍏冩暟鎹储寮?Maildir 瀛樺師濮嬫枃浠?PG 瀛樺厓鏁版嵁鐢ㄤ簬鍒楄〃/鎼滅储/鏈鏁般€?

CREATE TABLE IF NOT EXISTS mail_messages (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder        TEXT   NOT NULL DEFAULT 'inbox',   -- inbox/sent/trash/鑽夌绛?
    maildir_rel   TEXT   NOT NULL,                   -- 濡?new/<name> 鎴?Sent/<name>
    message_id    TEXT   NOT NULL DEFAULT '',
    subject       TEXT   NOT NULL DEFAULT '',
    from_address  TEXT   NOT NULL DEFAULT '',
    from_name     TEXT   NOT NULL DEFAULT '',
    to_addresses  TEXT   NOT NULL DEFAULT '',        -- 閫楀彿鍒嗛殧
    date          TIMESTAMPTZ,
    size_bytes    BIGINT NOT NULL DEFAULT 0,
    is_read       BOOLEAN NOT NULL DEFAULT FALSE,
    body_text     TEXT   NOT NULL DEFAULT '',        -- 绾枃鏈鏂?鎼滅储/鎽樿)
    html_body     TEXT   NOT NULL DEFAULT '',        -- HTML 姝ｆ枃(璇︽儏灞曠ず)
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, maildir_rel)
);

-- 鍒楄〃鏌ヨ
CREATE INDEX IF NOT EXISTS idx_mail_user_folder ON mail_messages (user_id, folder, created_at DESC);
-- 鏀朵欢绠辨湭璇绘暟
CREATE INDEX IF NOT EXISTS idx_mail_user_read ON mail_messages (user_id, is_read) WHERE folder = 'inbox';

-- 鍏ㄦ枃鎼滅储:subject/鍙戜欢浜?鏀朵欢浜?姝ｆ枃
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS search_tsv tsvector;

CREATE OR REPLACE FUNCTION mail_search_update() RETURNS trigger AS $$
BEGIN
    NEW.search_tsv := to_tsvector('simple',
        coalesce(NEW.subject, '') || ' ' ||
        coalesce(NEW.from_address, '') || ' ' ||
        coalesce(NEW.to_addresses, '') || ' ' ||
        coalesce(NEW.body_text, ''));
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_mail_search ON mail_messages;
CREATE TRIGGER trg_mail_search
    BEFORE INSERT OR UPDATE OF subject, from_address, to_addresses, body_text
    ON mail_messages
    FOR EACH ROW EXECUTE FUNCTION mail_search_update();

CREATE INDEX IF NOT EXISTS idx_mail_search ON mail_messages USING GIN (search_tsv);

-- -------------------------
-- 004_totp.sql
-- -------------------------
-- 004_totp.sql:鐢ㄦ埛鍙屽洜绱犺璇?TOTP)瀛楁銆?
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS totp_secret  TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS totp_enabled BOOLEAN NOT NULL DEFAULT FALSE;

-- -------------------------
-- 005_star.sql
-- -------------------------
-- 005_star.sql:閭欢鏄熸爣涓庣疆椤跺瓧娈点€?
ALTER TABLE mail_messages
    ADD COLUMN IF NOT EXISTS starred BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS pinned  BOOLEAN NOT NULL DEFAULT FALSE;

-- -------------------------
-- 006_auto.sql
-- -------------------------
-- 006_auto.sql:鐢ㄦ埛鑷姩鍖栧亸濂?鑷姩鍥炲/鑷姩杞彂)涓庨偖浠惰繃婊よ鍒欍€?
CREATE TABLE IF NOT EXISTS user_prefs (
    user_id            BIGINT  PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    auto_reply_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    auto_reply_subject TEXT    NOT NULL DEFAULT '',
    auto_reply_body    TEXT    NOT NULL DEFAULT '',
    forward_enabled    BOOLEAN NOT NULL DEFAULT FALSE,
    forward_address    TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS mail_filters (
    id      BIGSERIAL PRIMARY KEY,
    user_id BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    field   TEXT    NOT NULL,               -- from / subject / to
    pattern TEXT    NOT NULL,               -- 鍖归厤瀛愪覆(澶у皬鍐欎笉鏁忔劅)
    action  TEXT    NOT NULL,               -- read / star / trash
    active  BOOLEAN NOT NULL DEFAULT TRUE
);
CREATE INDEX IF NOT EXISTS idx_mail_filters_user ON mail_filters(user_id);

-- -------------------------
-- 007_imap.sql
-- -------------------------
-- 007_imap.sql:IMAP 鏂囦欢澶规敞鍐屼笌 UIDVALIDITY
-- imap_state 鍏间綔 IMAP 鏂囦欢澶规竻鍗?INBOX 涓庡唴缃枃浠跺す sent/trash/drafts 鏃犻渶娉ㄥ唽,
-- 浠?IMAP CREATE 鍒涘缓鐨勮嚜瀹氫箟鏂囦欢澶瑰湪姝ょ櫥璁?,骞舵寔涔呭寲鍚勬枃浠跺す鐨?UIDVALIDITY銆?

CREATE TABLE IF NOT EXISTS imap_state (
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder       TEXT   NOT NULL,               -- 灏忓啓鏂囦欢澶瑰悕,濡?inbox / sent / 鑷畾涔夊悕
    uid_validity BIGINT NOT NULL,
    PRIMARY KEY (user_id, folder)
);

-- -------------------------
-- 008_mail_threads.sql
-- -------------------------
-- 008_mail_threads.sql:閭欢浼氳瘽绾跨▼鏀寔(References/In-Reply-To 閾?銆?
-- 渚涗細璇濊鍥?threading)涓庡洖澶?杞彂鐨?References 澶存瀯閫犱娇鐢ㄣ€?

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS in_reply_to TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS "references" TEXT NOT NULL DEFAULT '';

-- -------------------------
-- 009_security.sql
-- -------------------------
-- 009_security.sql:鐧诲綍瀹¤涓庡瘑鐮侀噸缃护鐗屻€?

CREATE TABLE IF NOT EXISTS login_audit (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT REFERENCES users(id) ON DELETE CASCADE, -- 澶辫触鏃跺彲鑳芥湭鐭ョ敤鎴?
    ip             TEXT NOT NULL DEFAULT '',
    user_agent     TEXT NOT NULL DEFAULT '',
    success        BOOLEAN NOT NULL,
    failure_reason TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_login_audit_user ON login_audit(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS password_reset_tokens (
    token_hash TEXT PRIMARY KEY,          -- SHA-256(token),涓嶅瓨鏄庢枃
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_reset_tokens_user ON password_reset_tokens(user_id);

-- -------------------------
-- 010_groups.sql
-- -------------------------
-- 010_groups.sql:閭欢缁?aliases 涓€瀵瑰鎵╁睍)銆?
-- 閭欢缁勬妸鍦板潃鎶曢€掔粰澶氫釜鎴愬憳,鎴愬憳鍙互鏄敤鎴?鍒悕/鍏朵粬閭欢缁勩€?

CREATE TABLE IF NOT EXISTS mail_lists (
    id         BIGSERIAL PRIMARY KEY,
    domain_id  BIGINT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    address    TEXT NOT NULL UNIQUE,      -- 瀹屾暣鍦板潃,濡?team@example.com
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS mail_list_members (
    id      BIGSERIAL PRIMARY KEY,
    list_id BIGINT NOT NULL REFERENCES mail_lists(id) ON DELETE CASCADE,
    address TEXT NOT NULL,
    UNIQUE (list_id, address)
);

-- -------------------------
-- 011_contacts.sql
-- -------------------------
-- 011_contacts.sql:鐢ㄦ埛閫氳褰?鍐欎俊鏀朵欢浜鸿嚜鍔ㄨˉ鍏?銆?

CREATE TABLE IF NOT EXISTS contacts (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    email      TEXT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, email)
);

CREATE INDEX IF NOT EXISTS idx_contacts_user ON contacts(user_id, email);

-- -------------------------
-- 012_outbox_ext.sql
-- -------------------------
-- 012_outbox_ext.sql:澶栧彂闃熷垪鎵╁睍(瀹氭椂鍙戦€佷笌鐘舵€佹満)銆?
-- status: pending / delivered / failed / cancelled;send_at 涓虹┖琛ㄧず绔嬪嵆鍙戦€併€?

ALTER TABLE outbox ADD COLUMN IF NOT EXISTS send_at TIMESTAMPTZ;
ALTER TABLE outbox ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'pending';

CREATE INDEX IF NOT EXISTS idx_outbox_status ON outbox(status, next_attempt_at);

-- -------------------------
-- 013_calendar.sql
-- -------------------------
-- 013_calendar.sql:搴旂敤鍐呮棩鍘嗕簨浠?CalDAV 棰勭暀)銆?

CREATE TABLE IF NOT EXISTS calendar_events (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    start_at    TIMESTAMPTZ NOT NULL,
    end_at      TIMESTAMPTZ NOT NULL,
    all_day     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_calendar_user_time ON calendar_events(user_id, start_at, end_at);

-- -------------------------
-- 014_dmarc_reports.sql
-- -------------------------
-- 014_dmarc_reports.sql:鎺ユ敹鐨?DMARC 鑱氬悎鎶ュ憡(rua 閭欢瑙ｆ瀽鍚庡叆搴?銆?

CREATE TABLE IF NOT EXISTS dmarc_reports (
    id           BIGSERIAL PRIMARY KEY,
    from_domain  TEXT NOT NULL,               -- 鎶ュ憡缁勭粐鍩?鍙戜欢鍩?
    subject      TEXT NOT NULL DEFAULT '',
    report_xml   BYTEA NOT NULL,              -- 鍘熷 XML(gzip 瑙ｅ帇鍚?
    org_name     TEXT NOT NULL DEFAULT '',
    report_id    TEXT NOT NULL DEFAULT '',
    records      INTEGER NOT NULL DEFAULT 0,  -- 璁板綍鏁?
    pass_count   INTEGER NOT NULL DEFAULT 0,  -- DMARC 閫氳繃璁板綍鏁?
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_dmarc_reports_time ON dmarc_reports(received_at DESC);

-- -------------------------
-- 015_schema_comments.sql
-- -------------------------
-- 015_schema_comments.sql:琛ュ叏鍏ㄩ儴琛ㄦ敞閲婁笌瀛楁娉ㄩ噴銆?

-- ---------------------------------------------------------------------------
-- 鍩?/ 鐢ㄦ埛 / 鍒悕
-- ---------------------------------------------------------------------------

COMMENT ON TABLE domains IS '閭欢鍩?鏈湇鍔″櫒鎵樼鐨勫煙鍚嶅強鍏?DKIM 瀵嗛挜';
COMMENT ON COLUMN domains.id IS '涓婚敭';
COMMENT ON COLUMN domains.name IS '鍩熷悕,鍏ㄥ眬鍞竴';
COMMENT ON COLUMN domains.is_primary IS '鏄惁涓诲煙(绯荤粺鍒濆鍖栨椂鍒涘缓鐨勭涓€涓煙)';
COMMENT ON COLUMN domains.dkim_private_key IS 'DKIM 绉侀挜 PEM,鐢ㄤ簬澶栧彂閭欢绛惧悕';
COMMENT ON COLUMN domains.dkim_public_key IS 'DKIM 鍏挜 PEM,渚?DNS TXT 璁板綍鍙戝竷';
COMMENT ON COLUMN domains.created_at IS '鍒涘缓鏃堕棿';

COMMENT ON TABLE users IS '閭鐢ㄦ埛璐﹀彿';
COMMENT ON COLUMN users.id IS '涓婚敭';
COMMENT ON COLUMN users.domain_id IS '鎵€灞炲煙 ID,澶栭敭 domains.id';
COMMENT ON COLUMN users.local_part IS '閭鏈湴閮ㄥ垎(@ 鍓?,涓?domain_id 鑱斿悎鍞竴';
COMMENT ON COLUMN users.password_hash IS '瀵嗙爜 argon2id 鍝堝笇';
COMMENT ON COLUMN users.display_name IS '鏄剧ず鍚嶇О';
COMMENT ON COLUMN users.quota_bytes IS '閭瀹归噺閰嶉(瀛楄妭)';
COMMENT ON COLUMN users.used_bytes IS '宸蹭娇鐢ㄥ閲?瀛楄妭)';
COMMENT ON COLUMN users.is_admin IS '鏄惁绠＄悊鍛?;
COMMENT ON COLUMN users.is_active IS '鏄惁鍚敤(鍋滅敤鍚庣姝㈢櫥褰曚笌鎶曢€?';
COMMENT ON COLUMN users.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN users.totp_secret IS 'TOTP 鍙屽洜绱犺璇佸瘑閽?Base32)';
COMMENT ON COLUMN users.totp_enabled IS '鏄惁鍚敤 TOTP 鍙屽洜绱犺璇?;

COMMENT ON TABLE aliases IS '閭欢鍒悕:灏嗘煇鍦板潃鐨勬潵淇¤浆鍙戝埌鐩爣鍦板潃';
COMMENT ON COLUMN aliases.id IS '涓婚敭';
COMMENT ON COLUMN aliases.domain_id IS '鎵€灞炲煙 ID,澶栭敭 domains.id';
COMMENT ON COLUMN aliases.local_part IS '鍒悕鏈湴閮ㄥ垎(@ 鍓?,涓?domain_id 鑱斿悎鍞竴';
COMMENT ON COLUMN aliases.target_address IS '杞彂鐩爣閭鍦板潃';
COMMENT ON COLUMN aliases.is_active IS '鏄惁鍚敤';
COMMENT ON COLUMN aliases.created_at IS '鍒涘缓鏃堕棿';

-- ---------------------------------------------------------------------------
-- 澶栧彂闃熷垪
-- ---------------------------------------------------------------------------

COMMENT ON TABLE outbox IS '澶栧彂閭欢闃熷垪:寰呮姇閫?瀹氭椂鎶曢€掔殑澶栧彂閭欢';
COMMENT ON COLUMN outbox.id IS '涓婚敭';
COMMENT ON COLUMN outbox.from_address IS '鍙戜欢浜哄湴鍧€';
COMMENT ON COLUMN outbox.rcpt_address IS '鏀朵欢浜哄湴鍧€(姣忎釜鏀朵欢浜轰竴鏉¤褰?';
COMMENT ON COLUMN outbox.data IS '閭欢鍘熷鍐呭(RFC 5322)';
COMMENT ON COLUMN outbox.attempts IS '宸插皾璇曟姇閫掓鏁?;
COMMENT ON COLUMN outbox.max_attempts IS '鏈€澶у皾璇曟鏁?;
COMMENT ON COLUMN outbox.next_attempt_at IS '涓嬫灏濊瘯鎶曢€掓椂闂?;
COMMENT ON COLUMN outbox.last_error IS '鏈€杩戜竴娆℃姇閫掑け璐ョ殑閿欒淇℃伅';
COMMENT ON COLUMN outbox.created_at IS '鍏ラ槦鏃堕棿';
COMMENT ON COLUMN outbox.delivered_at IS '鎶曢€掓垚鍔熸椂闂?NULL 琛ㄧず鏈姇閫?;
COMMENT ON COLUMN outbox.send_at IS '瀹氭椂鍙戦€佹椂闂?NULL 琛ㄧず绔嬪嵆鍙戦€?;
COMMENT ON COLUMN outbox.status IS '鎶曢€掔姸鎬?pending / delivered / failed / cancelled';

-- ---------------------------------------------------------------------------
-- 閭欢绱㈠紩
-- ---------------------------------------------------------------------------

COMMENT ON TABLE mail_messages IS '閭欢鍏冩暟鎹储寮?Maildir 瀛樺師濮嬫枃浠?鏈〃瀛樺厓鏁版嵁鐢ㄤ簬鍒楄〃/鎼滅储/鏈鏁?;
COMMENT ON COLUMN mail_messages.id IS '涓婚敭';
COMMENT ON COLUMN mail_messages.user_id IS '鎵€灞炵敤鎴?ID,澶栭敭 users.id';
COMMENT ON COLUMN mail_messages.folder IS '鎵€鍦ㄦ枃浠跺す:inbox / sent / trash / drafts / 鑷畾涔?;
COMMENT ON COLUMN mail_messages.maildir_rel IS 'Maildir 鐩稿璺緞,濡?new/<name> 鎴?Sent/<name>';
COMMENT ON COLUMN mail_messages.message_id IS '閭欢 Message-ID 澶?;
COMMENT ON COLUMN mail_messages.subject IS '閭欢涓婚';
COMMENT ON COLUMN mail_messages.from_address IS '鍙戜欢浜哄湴鍧€';
COMMENT ON COLUMN mail_messages.from_name IS '鍙戜欢浜烘樉绀哄悕绉?;
COMMENT ON COLUMN mail_messages.to_addresses IS '鏀朵欢浜哄湴鍧€鍒楄〃,閫楀彿鍒嗛殧';
COMMENT ON COLUMN mail_messages.date IS '閭欢 Date 澶存椂闂?;
COMMENT ON COLUMN mail_messages.size_bytes IS '閭欢鍘熷鏂囦欢澶у皬(瀛楄妭)';
COMMENT ON COLUMN mail_messages.is_read IS '鏄惁宸茶';
COMMENT ON COLUMN mail_messages.body_text IS '绾枃鏈鏂?鐢ㄤ簬鎼滅储涓庡垪琛ㄦ憳瑕?';
COMMENT ON COLUMN mail_messages.html_body IS 'HTML 姝ｆ枃(鐢ㄤ簬璇︽儏灞曠ず)';
COMMENT ON COLUMN mail_messages.created_at IS '鍏ュ簱鏃堕棿';
COMMENT ON COLUMN mail_messages.search_tsv IS '鍏ㄦ枃鎼滅储 tsvector,鐢辫Е鍙戝櫒鑷姩缁存姢';
COMMENT ON COLUMN mail_messages.starred IS '鏄惁鏄熸爣';
COMMENT ON COLUMN mail_messages.pinned IS '鏄惁缃《';
COMMENT ON COLUMN mail_messages.in_reply_to IS 'In-Reply-To 澶?鐢ㄤ簬浼氳瘽绾跨▼鍏宠仈';
COMMENT ON COLUMN mail_messages."references" IS 'References 澶?鐢ㄤ簬浼氳瘽绾跨▼涓庡洖澶嶉摼鏋勯€?;

COMMENT ON FUNCTION mail_search_update() IS '瑙﹀彂鍣ㄥ嚱鏁?鑷姩缁存姢 mail_messages.search_tsv 鍏ㄦ枃鎼滅储鍚戦噺';

-- ---------------------------------------------------------------------------
-- 鑷姩鍖?/ 杩囨护瑙勫垯
-- ---------------------------------------------------------------------------

COMMENT ON TABLE user_prefs IS '鐢ㄦ埛鑷姩鍖栧亸濂?鑷姩鍥炲涓庤嚜鍔ㄨ浆鍙?;
COMMENT ON COLUMN user_prefs.user_id IS '鎵€灞炵敤鎴?ID(涓婚敭),澶栭敭 users.id';
COMMENT ON COLUMN user_prefs.auto_reply_enabled IS '鏄惁鍚敤鑷姩鍥炲';
COMMENT ON COLUMN user_prefs.auto_reply_subject IS '鑷姩鍥炲涓婚';
COMMENT ON COLUMN user_prefs.auto_reply_body IS '鑷姩鍥炲姝ｆ枃';
COMMENT ON COLUMN user_prefs.forward_enabled IS '鏄惁鍚敤鑷姩杞彂';
COMMENT ON COLUMN user_prefs.forward_address IS '鑷姩杞彂鐩爣鍦板潃';

COMMENT ON TABLE mail_filters IS '閭欢杩囨护瑙勫垯';
COMMENT ON COLUMN mail_filters.id IS '涓婚敭';
COMMENT ON COLUMN mail_filters.user_id IS '鎵€灞炵敤鎴?ID,澶栭敭 users.id';
COMMENT ON COLUMN mail_filters.field IS '鍖归厤瀛楁:from / subject / to';
COMMENT ON COLUMN mail_filters.pattern IS '鍖归厤瀛愪覆(澶у皬鍐欎笉鏁忔劅)';
COMMENT ON COLUMN mail_filters.action IS '鍛戒腑鍔ㄤ綔:read / star / trash';
COMMENT ON COLUMN mail_filters.active IS '鏄惁鍚敤';

-- ---------------------------------------------------------------------------
-- IMAP
-- ---------------------------------------------------------------------------

COMMENT ON TABLE imap_state IS 'IMAP 鏂囦欢澶规敞鍐屼笌 UIDVALIDITY;INBOX 涓庡唴缃枃浠跺す sent/trash/drafts 鏃犻渶娉ㄥ唽,浠?IMAP CREATE 鍒涘缓鐨勮嚜瀹氫箟鏂囦欢澶瑰湪姝ょ櫥璁?;
COMMENT ON COLUMN imap_state.user_id IS '鎵€灞炵敤鎴?ID,澶栭敭 users.id';
COMMENT ON COLUMN imap_state.folder IS '灏忓啓鏂囦欢澶瑰悕,濡?inbox / sent / 鑷畾涔夊悕';
COMMENT ON COLUMN imap_state.uid_validity IS '璇ユ枃浠跺す鐨?IMAP UIDVALIDITY';

-- ---------------------------------------------------------------------------
-- 瀹夊叏
-- ---------------------------------------------------------------------------

COMMENT ON TABLE login_audit IS '鐧诲綍瀹¤鏃ュ織';
COMMENT ON COLUMN login_audit.id IS '涓婚敭';
COMMENT ON COLUMN login_audit.user_id IS '鐢ㄦ埛 ID,澶栭敭 users.id;鐧诲綍澶辫触鏃跺彲鑳戒负绌?;
COMMENT ON COLUMN login_audit.ip IS '瀹㈡埛绔?IP';
COMMENT ON COLUMN login_audit.user_agent IS '瀹㈡埛绔?User-Agent';
COMMENT ON COLUMN login_audit.success IS '鐧诲綍鏄惁鎴愬姛';
COMMENT ON COLUMN login_audit.failure_reason IS '澶辫触鍘熷洜(鎴愬姛鏃朵负绌?';
COMMENT ON COLUMN login_audit.created_at IS '璁板綍鏃堕棿';

COMMENT ON TABLE password_reset_tokens IS '瀵嗙爜閲嶇疆浠ょ墝';
COMMENT ON COLUMN password_reset_tokens.token_hash IS 'SHA-256(token) 鍝堝笇(涓婚敭),涓嶅瓨鏄庢枃浠ょ墝';
COMMENT ON COLUMN password_reset_tokens.user_id IS '鎵€灞炵敤鎴?ID,澶栭敭 users.id';
COMMENT ON COLUMN password_reset_tokens.expires_at IS '浠ょ墝杩囨湡鏃堕棿';
COMMENT ON COLUMN password_reset_tokens.used_at IS '浠ょ墝浣跨敤鏃堕棿,NULL 琛ㄧず鏈娇鐢?;

-- ---------------------------------------------------------------------------
-- 閭欢缁?
-- ---------------------------------------------------------------------------

COMMENT ON TABLE mail_lists IS '閭欢缁?鎶婂彂寰€缁勫湴鍧€鐨勯偖浠舵姇閫掔粰澶氫釜鎴愬憳';
COMMENT ON COLUMN mail_lists.id IS '涓婚敭';
COMMENT ON COLUMN mail_lists.domain_id IS '鎵€灞炲煙 ID,澶栭敭 domains.id';
COMMENT ON COLUMN mail_lists.address IS '閭欢缁勫畬鏁村湴鍧€,濡?team@example.com';
COMMENT ON COLUMN mail_lists.is_active IS '鏄惁鍚敤';
COMMENT ON COLUMN mail_lists.created_at IS '鍒涘缓鏃堕棿';

COMMENT ON TABLE mail_list_members IS '閭欢缁勬垚鍛?鎴愬憳鍙互鏄敤鎴?鍒悕/鍏朵粬閭欢缁?;
COMMENT ON COLUMN mail_list_members.id IS '涓婚敭';
COMMENT ON COLUMN mail_list_members.list_id IS '鎵€灞為偖浠剁粍 ID,澶栭敭 mail_lists.id';
COMMENT ON COLUMN mail_list_members.address IS '鎴愬憳閭鍦板潃';

-- ---------------------------------------------------------------------------
-- 閫氳褰?
-- ---------------------------------------------------------------------------

COMMENT ON TABLE contacts IS '鐢ㄦ埛閫氳褰?鐢ㄤ簬鍐欎俊鏀朵欢浜鸿嚜鍔ㄨˉ鍏?;
COMMENT ON COLUMN contacts.id IS '涓婚敭';
COMMENT ON COLUMN contacts.user_id IS '鎵€灞炵敤鎴?ID,澶栭敭 users.id';
COMMENT ON COLUMN contacts.email IS '鑱旂郴浜洪偖绠卞湴鍧€,涓?user_id 鑱斿悎鍞竴';
COMMENT ON COLUMN contacts.name IS '鑱旂郴浜烘樉绀哄悕绉?;
COMMENT ON COLUMN contacts.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN contacts.updated_at IS '鏈€杩戞洿鏂版椂闂?;

-- ---------------------------------------------------------------------------
-- 鏃ュ巻
-- ---------------------------------------------------------------------------

COMMENT ON TABLE calendar_events IS '搴旂敤鍐呮棩鍘嗕簨浠?CalDAV 棰勭暀)';
COMMENT ON COLUMN calendar_events.id IS '涓婚敭';
COMMENT ON COLUMN calendar_events.user_id IS '鎵€灞炵敤鎴?ID,澶栭敭 users.id';
COMMENT ON COLUMN calendar_events.title IS '浜嬩欢鏍囬';
COMMENT ON COLUMN calendar_events.description IS '浜嬩欢鎻忚堪';
COMMENT ON COLUMN calendar_events.start_at IS '寮€濮嬫椂闂?;
COMMENT ON COLUMN calendar_events.end_at IS '缁撴潫鏃堕棿';
COMMENT ON COLUMN calendar_events.all_day IS '鏄惁鍏ㄥぉ浜嬩欢';
COMMENT ON COLUMN calendar_events.created_at IS '鍒涘缓鏃堕棿';

-- ---------------------------------------------------------------------------
-- DMARC 鎶ュ憡
-- ---------------------------------------------------------------------------

COMMENT ON TABLE dmarc_reports IS '鎺ユ敹鐨?DMARC 鑱氬悎鎶ュ憡(rua 閭欢瑙ｆ瀽鍚庡叆搴?';
COMMENT ON COLUMN dmarc_reports.id IS '涓婚敭';
COMMENT ON COLUMN dmarc_reports.from_domain IS '鎶ュ憡缁勭粐鍩?鍙戜欢鍩?';
COMMENT ON COLUMN dmarc_reports.subject IS '鎶ュ憡閭欢涓婚';
COMMENT ON COLUMN dmarc_reports.report_xml IS '鍘熷 XML 鎶ュ憡鍐呭(gzip 瑙ｅ帇鍚?';
COMMENT ON COLUMN dmarc_reports.org_name IS '鎶ュ憡缁勭粐鍚嶇О';
COMMENT ON COLUMN dmarc_reports.report_id IS '鎶ュ憡 ID';
COMMENT ON COLUMN dmarc_reports.records IS '鎶ュ憡涓殑璁板綍鏉℃暟';
COMMENT ON COLUMN dmarc_reports.pass_count IS 'DMARC 鏍￠獙閫氳繃鐨勮褰曟暟';
COMMENT ON COLUMN dmarc_reports.received_at IS '鎶ュ憡鎺ユ敹鏃堕棿';

-- -------------------------
-- 016_soft_delete.sql
-- -------------------------
-- 016_soft_delete.sql:杞垹闄や笌鏍囧噯瀹¤瀛楁(瑙?AGENTS.md 搂3.1 鏁版嵁搴撹〃缁撴瀯鏍囧噯)銆?
-- 鏍囧噯瀛楁:id / created_by / created_at / updated_by / updated_at / is_deleted / deleted_by / deleted_at銆?
-- 杩藉姞鍨嬭〃(outbox / login_audit / dmarc_reports / password_reset_tokens)琛ラ綈瀛楁浣嗚眮鍏嶈蒋鍒犺繃婊?
-- 鍏剁敓鍛藉懆鏈熺敱 status / used_at / expires_at 椹卞姩銆?

-- ---------------------------------------------------------------------------
-- 1. 鏍稿績涓氬姟琛ㄨˉ鏍囧噯瀛楁(宸叉湁 id 涓?created_at,澶嶇敤)
-- ---------------------------------------------------------------------------

ALTER TABLE domains
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE aliases
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE mail_messages
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE mail_filters
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE mail_list_members
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE contacts
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE calendar_events
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- ---------------------------------------------------------------------------
-- 2. 鏃犺嚜澧炰富閿殑琛ㄩ噸鏋勪富閿?id BIGSERIAL 鍙栦唬澶嶅悎/鑷劧涓婚敭)
-- ---------------------------------------------------------------------------

-- user_prefs:PK user_id 鈫?id,user_id 淇濈暀鏅€氬敮涓€(鍋忓ソ琛屼笉浼氳杞垹,鏃犻渶閮ㄥ垎绱㈠紩)銆?
ALTER TABLE user_prefs DROP CONSTRAINT IF EXISTS user_prefs_pkey;
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS id         BIGSERIAL PRIMARY KEY,
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_prefs_user ON user_prefs(user_id);

-- imap_state:PK (user_id,folder) 鈫?id,鍘熼敭鏀归儴鍒嗗敮涓€绱㈠紩(杞垹鍚庡彲閲嶅缓鍚屽悕鏂囦欢澶?銆?
ALTER TABLE imap_state DROP CONSTRAINT IF EXISTS imap_state_pkey;
ALTER TABLE imap_state
    ADD COLUMN IF NOT EXISTS id         BIGSERIAL PRIMARY KEY,
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS uq_imap_state_user_folder
    ON imap_state(user_id, folder) WHERE NOT is_deleted;

-- password_reset_tokens:PK token_hash 鈫?id,token_hash 淇濈暀鏅€氬敮涓€(杩藉姞鍨?璞佸厤杞垹杩囨护)銆?
ALTER TABLE password_reset_tokens DROP CONSTRAINT IF EXISTS password_reset_tokens_pkey;
ALTER TABLE password_reset_tokens
    ADD COLUMN IF NOT EXISTS id         BIGSERIAL PRIMARY KEY,
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS uq_reset_tokens_hash ON password_reset_tokens(token_hash);

-- ---------------------------------------------------------------------------
-- 3. 涓氬姟鍞竴绾︽潫鏀归儴鍒嗗敮涓€绱㈠紩(WHERE NOT is_deleted,杞垹鍚庡彲閲嶅缓鍚屽悕璁板綍)
-- ---------------------------------------------------------------------------

ALTER TABLE domains DROP CONSTRAINT IF EXISTS domains_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_domains_name
    ON domains(name) WHERE NOT is_deleted;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_domain_id_local_part_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_domain_local
    ON users(domain_id, local_part) WHERE NOT is_deleted;

ALTER TABLE aliases DROP CONSTRAINT IF EXISTS aliases_domain_id_local_part_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_aliases_domain_local
    ON aliases(domain_id, local_part) WHERE NOT is_deleted;

ALTER TABLE mail_messages DROP CONSTRAINT IF EXISTS mail_messages_user_id_maildir_rel_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_messages_user_rel
    ON mail_messages(user_id, maildir_rel) WHERE NOT is_deleted;

ALTER TABLE contacts DROP CONSTRAINT IF EXISTS contacts_user_id_email_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_contacts_user_email
    ON contacts(user_id, email) WHERE NOT is_deleted;

ALTER TABLE mail_lists DROP CONSTRAINT IF EXISTS mail_lists_address_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_lists_address
    ON mail_lists(address) WHERE NOT is_deleted;

ALTER TABLE mail_list_members DROP CONSTRAINT IF EXISTS mail_list_members_list_id_address_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_list_members_list_addr
    ON mail_list_members(list_id, address) WHERE NOT is_deleted;

-- 鐑矾寰勭储寮曢噸寤轰负閮ㄥ垎绱㈠紩
DROP INDEX IF EXISTS idx_mail_user_folder;
CREATE INDEX IF NOT EXISTS idx_mail_user_folder
    ON mail_messages(user_id, folder, created_at DESC) WHERE NOT is_deleted;
DROP INDEX IF EXISTS idx_mail_user_read;
CREATE INDEX IF NOT EXISTS idx_mail_user_read
    ON mail_messages(user_id, is_read) WHERE folder = 'inbox' AND NOT is_deleted;
DROP INDEX IF EXISTS idx_contacts_user;
CREATE INDEX IF NOT EXISTS idx_contacts_user
    ON contacts(user_id, email) WHERE NOT is_deleted;

-- ---------------------------------------------------------------------------
-- 4. 杩藉姞鍨嬭〃琛ユ爣鍑嗗瓧娈?璞佸厤杞垹杩囨护:鐢熷懡鍛ㄦ湡鐢?status/used_at 椹卞姩)
-- ---------------------------------------------------------------------------

ALTER TABLE outbox
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE login_audit
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE dmarc_reports
    ADD COLUMN IF NOT EXISTS created_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_by BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- ---------------------------------------------------------------------------
-- 5. 鏂板瓧娈垫敞閲?娌跨敤 015 鏍峰紡)
-- ---------------------------------------------------------------------------

COMMENT ON COLUMN domains.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN domains.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN domains.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN domains.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN domains.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN domains.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN users.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN users.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN users.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN users.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN users.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN users.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN aliases.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN aliases.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN aliases.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN aliases.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN aliases.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN aliases.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN mail_messages.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_messages.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_messages.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_messages.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?杞垹闄?';
COMMENT ON COLUMN mail_messages.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_messages.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN mail_filters.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_filters.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_filters.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_filters.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_filters.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN mail_filters.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_filters.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN user_prefs.id IS '涓婚敭';
COMMENT ON COLUMN user_prefs.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN user_prefs.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN user_prefs.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN user_prefs.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN user_prefs.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN user_prefs.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN user_prefs.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN imap_state.id IS '涓婚敭';
COMMENT ON COLUMN imap_state.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN imap_state.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN imap_state.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN imap_state.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN imap_state.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?鏂囦欢澶规敞閿€涓鸿蒋鍒犻櫎)';
COMMENT ON COLUMN imap_state.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN imap_state.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN mail_lists.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_lists.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_lists.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_lists.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN mail_lists.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_lists.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN mail_list_members.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_list_members.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_list_members.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_list_members.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_list_members.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN mail_list_members.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_list_members.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN contacts.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN contacts.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN contacts.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN contacts.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN contacts.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN calendar_events.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN calendar_events.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN calendar_events.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN calendar_events.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN calendar_events.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN calendar_events.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN outbox.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN outbox.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩;杩藉姞鍨嬭〃,璞佸厤杞垹杩囨护)';
COMMENT ON COLUMN outbox.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN outbox.is_deleted IS '鏄惁鍒犻櫎(淇濈暀瀛楁;闃熷垪鐢熷懡鍛ㄦ湡鐢?status 椹卞姩,涓嶅仛杞垹杩囨护)';
COMMENT ON COLUMN outbox.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN outbox.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN login_audit.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩;瀹¤鏃ュ織鎭掍负绯荤粺鍐欏叆)';
COMMENT ON COLUMN login_audit.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩;杩藉姞鍨嬭〃,璞佸厤杞垹杩囨护)';
COMMENT ON COLUMN login_audit.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN login_audit.is_deleted IS '鏄惁鍒犻櫎(淇濈暀瀛楁;瀹¤鏃ュ織鍙拷鍔?涓嶅仛杞垹杩囨护)';
COMMENT ON COLUMN login_audit.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN login_audit.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN password_reset_tokens.id IS '涓婚敭';
COMMENT ON COLUMN password_reset_tokens.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN password_reset_tokens.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN password_reset_tokens.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩;杩藉姞鍨嬭〃,璞佸厤杞垹杩囨护)';
COMMENT ON COLUMN password_reset_tokens.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN password_reset_tokens.is_deleted IS '鏄惁鍒犻櫎(淇濈暀瀛楁;浠ょ墝鐢熷懡鍛ㄦ湡鐢?used_at/expires_at 椹卞姩)';
COMMENT ON COLUMN password_reset_tokens.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN password_reset_tokens.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

COMMENT ON COLUMN dmarc_reports.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩;鎶ュ憡鎭掍负绯荤粺鍐欏叆)';
COMMENT ON COLUMN dmarc_reports.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩;杩藉姞鍨嬭〃,璞佸厤杞垹杩囨护)';
COMMENT ON COLUMN dmarc_reports.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN dmarc_reports.is_deleted IS '鏄惁鍒犻櫎(淇濈暀瀛楁;鎶ュ憡鍙拷鍔?涓嶅仛杞垹杩囨护)';
COMMENT ON COLUMN dmarc_reports.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN dmarc_reports.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

-- -------------------------
-- 017_all_sent_index.sql
-- -------------------------
-- 017_all_sent_index.sql:銆屾墍鏈夊凡鍙戦€併€嶈櫄鎷熻鍥剧殑閮ㄥ垎绱㈠紩銆?
-- 鏌ヨ褰㈡€?user_id + lower(from_address) 绛夊€?+ folder <> 'trash' + NOT is_deleted,鎸?date 鍊掑簭鍒嗛〉銆?

CREATE INDEX IF NOT EXISTS idx_mail_user_allsent
    ON mail_messages (user_id, lower(from_address), date DESC)
    WHERE folder <> 'trash' AND NOT is_deleted;

-- -------------------------
-- 018_search_weights.sql
-- -------------------------
-- 018_search_weights.sql:鍏ㄦ枃妫€绱㈠崌绾р€斺€斿姞鏉?tsvector(涓婚 A / 鍙戜欢浜?鏀朵欢浜?B / 姝ｆ枃 C),
-- 鎼滅储缁撴灉鎸?ts_rank_cd 鐩稿叧搴﹀姞鏉冩帓搴?V4 璺嚎鍥?鍏ㄦ枃妫€绱㈠崌绾?銆?

CREATE OR REPLACE FUNCTION mail_search_update() RETURNS trigger AS $$
BEGIN
    NEW.search_tsv :=
        setweight(to_tsvector('simple', coalesce(NEW.subject, '')), 'A') ||
        setweight(to_tsvector('simple', coalesce(NEW.from_address, '') || ' ' || coalesce(NEW.to_addresses, '')), 'B') ||
        setweight(to_tsvector('simple', coalesce(NEW.body_text, '')), 'C');
    RETURN NEW;
END $$ LANGUAGE plpgsql;

-- 瀛橀噺鍥炲～:瑙﹀彂鍣ㄤ负 BEFORE UPDATE OF subject,閲嶅啓 subject 鍗宠Е鍙?search_tsv 閲嶅缓
UPDATE mail_messages SET subject = subject;

-- -------------------------
-- 019_archive.sql
-- -------------------------
-- 019_archive.sql:鑷姩褰掓。绛栫暐(V4 璺嚎鍥?褰掓。鏂囦欢澶逛笌鑷姩褰掓。绛栫暐)銆?
-- 褰掓。鏂囦欢澶?archive 涓烘爣鍑嗘枃浠跺す(涓?inbox/sent 鍚岀骇),绛栫暐瀛樹簬 user_prefs銆?

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS archive_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS archive_days    INT     NOT NULL DEFAULT 30;

COMMENT ON COLUMN user_prefs.archive_enabled IS '鏄惁鍚敤鑷姩褰掓。:TRUE=鏀朵欢绠变腑瓒呰繃 archive_days 澶╃殑閭欢鑷姩绉诲叆褰掓。鏂囦欢澶?;
COMMENT ON COLUMN user_prefs.archive_days IS '鑷姩褰掓。澶╂暟闃堝€?鏀朵欢绠变腑鏃╀簬璇ュぉ鏁扮殑閭欢琚綊妗?';

-- -------------------------
-- 020_dmarc_outbound.sql
-- -------------------------
-- 020_dmarc_outbound.sql:鍑虹珯 DMARC 鑱氬悎鎶ュ憡(V4 璺嚎鍥?rua 鎶ュ憡鍙戦€?銆?
-- 鍏ョ珯閭欢鐨?DMARC 璁よ瘉缁撴灉閫愭潯璁板綍,姣忔棩鎸夋簮鍩熻仛鍚堢敓鎴愯仛鍚堟姤鍛婂彂寰€鍏?rua 鍦板潃銆?

CREATE TABLE IF NOT EXISTS dmarc_auth_events (
    id            BIGSERIAL PRIMARY KEY,
    from_domain   TEXT NOT NULL,               -- RFC5322 From 鍩?鎶ュ憡鐩爣鍩?
    envelope_from TEXT NOT NULL DEFAULT '',    -- 淇″皝鍙戜欢鍦板潃
    source_ip     TEXT NOT NULL DEFAULT '',    -- 鏉ユ簮 IP
    spf_pass      BOOLEAN NOT NULL DEFAULT FALSE,
    dkim_pass     BOOLEAN NOT NULL DEFAULT FALSE,
    disposition   TEXT NOT NULL DEFAULT 'none',-- 绛栫暐澶勭疆:none / quarantine / reject
    reported      BOOLEAN NOT NULL DEFAULT FALSE,
    created_by    BIGINT      NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by    BIGINT      NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted    BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by    BIGINT      NOT NULL DEFAULT 0,
    deleted_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_dmarc_auth_events_pending ON dmarc_auth_events (from_domain, created_at) WHERE NOT reported;

COMMENT ON TABLE dmarc_auth_events IS '鍏ョ珯閭欢 DMARC 璁よ瘉缁撴灉璁板綍(杩藉姞鍨?渚涘嚭绔?rua 鑱氬悎鎶ュ憡鐢熸垚)';
COMMENT ON COLUMN dmarc_auth_events.from_domain IS 'RFC5322 From 澶村煙鍚?鑱氬悎鎶ュ憡鐨勭洰鏍囧煙';
COMMENT ON COLUMN dmarc_auth_events.envelope_from IS 'SMTP 淇″皝鍙戜欢鍦板潃(MAIL FROM)';
COMMENT ON COLUMN dmarc_auth_events.source_ip IS '鎶曢€掓潵婧?IP';
COMMENT ON COLUMN dmarc_auth_events.spf_pass IS 'SPF 鏍￠獙鏄惁閫氳繃';
COMMENT ON COLUMN dmarc_auth_events.dkim_pass IS 'DKIM 鏍￠獙鏄惁閫氳繃';
COMMENT ON COLUMN dmarc_auth_events.disposition IS 'DMARC 绛栫暐澶勭疆缁撴灉:none/quarantine/reject';
COMMENT ON COLUMN dmarc_auth_events.reported IS '鏄惁宸茬撼鍏ュ嚭绔欒仛鍚堟姤鍛?;
COMMENT ON COLUMN dmarc_auth_events.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN dmarc_auth_events.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN dmarc_auth_events.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN dmarc_auth_events.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN dmarc_auth_events.is_deleted IS '鏄惁鍒犻櫎(杩藉姞鍨嬭〃,鎭掍负 FALSE)';
COMMENT ON COLUMN dmarc_auth_events.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN dmarc_auth_events.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 021_rbac.sql
-- -------------------------
-- 021_rbac.sql:RBAC 鏉冮檺鍩哄骇(瑙掕壊 / 瑙掕壊鏉冮檺鐐?/ 鐢ㄦ埛-瑙掕壊缁戝畾)銆?
-- 瀹屽叏鍔ㄦ€佽鑹叉ā鍨?瑙掕壊涓庣粦瀹氬叏閮ㄥ彲閰?鏉冮檺鐐规竻鍗曚负浠ｇ爜娉ㄥ唽琛?internal/auth/rbac.go),
-- 鏂板鍔熻兘鍙姞浠ｇ爜甯搁噺鏃犻渶杩佺Щ銆傚唴缃鑹叉潈闄愮敱浠ｇ爜鍦ㄥ惎鍔ㄦ椂鍚屾(骞傜瓑,瑙?store.SyncBuiltinRoles)銆?

CREATE TABLE IF NOT EXISTS roles (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT        NOT NULL,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    is_builtin  BOOLEAN     NOT NULL DEFAULT FALSE,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_roles_code ON roles(code) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS role_permissions (
    id          BIGSERIAL PRIMARY KEY,
    role_id     BIGINT      NOT NULL REFERENCES roles(id),
    permission  TEXT        NOT NULL,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_role_permissions_role_perm
    ON role_permissions(role_id, permission) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS user_roles (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users(id),
    role_id     BIGINT      NOT NULL REFERENCES roles(id),
    domain_id   BIGINT      NOT NULL DEFAULT 0, -- 0=鍏ㄥ眬鐢熸晥;闈?0=浠呭璇ュ煙鐢熸晥
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_user_roles_user_role_domain
    ON user_roles(user_id, role_id, domain_id) WHERE NOT is_deleted;

-- 鍐呯疆瑙掕壊鎾(骞傜瓑;鍚嶇О/鎻忚堪涓?auth.BuiltinRoles 妯℃澘淇濇寔涓€鑷?
INSERT INTO roles (code, name, description, is_builtin, created_by, updated_by) VALUES
    ('super_admin',  '瓒呯骇绠＄悊鍛?, '鍏ㄥ眬鍏ㄩ儴鏉冮檺,鐢辨棫 is_admin 绠＄悊鍛樿嚜鍔ㄨ縼绉?, TRUE, 0, 0),
    ('domain_admin', '鍩熺鐞嗗憳',   '浠呯鐞嗙粦瀹氬煙鐨勭敤鎴?鍒悕/閭欢缁?,           TRUE, 0, 0),
    ('auditor',      '瀹¤鍛?,     '鍏ㄥ眬鍙涓庡璁℃潈闄?,                       TRUE, 0, 0)
ON CONFLICT (code) WHERE NOT is_deleted DO NOTHING;

-- 鍏煎杩佺Щ:鐜版湁 is_admin 鐢ㄦ埛鑷姩鑾峰緱 super_admin 鍏ㄥ眬缁戝畾,鏃ц涔夌瓑浠蜂繚鐣?
INSERT INTO user_roles (user_id, role_id, domain_id, created_by, updated_by)
SELECT u.id, r.id, 0, 0, 0
FROM users u
JOIN roles r ON r.code = 'super_admin' AND NOT r.is_deleted
WHERE u.is_admin AND NOT u.is_deleted
ON CONFLICT (user_id, role_id, domain_id) WHERE NOT is_deleted DO NOTHING;

COMMENT ON TABLE roles IS 'RBAC 瑙掕壊瀹氫箟(鍐呯疆瑙掕壊绂佸垹)';
COMMENT ON COLUMN roles.code IS '瑙掕壊缂栫爜,鍏ㄥ眬鍞竴(閮ㄥ垎绱㈠紩,杞垹鍚庡彲閲嶅缓)';
COMMENT ON COLUMN roles.name IS '瑙掕壊鏄剧ず鍚嶇О';
COMMENT ON COLUMN roles.description IS '瑙掕壊鐢ㄩ€旇鏄?;
COMMENT ON COLUMN roles.is_builtin IS '鏄惁鍐呯疆瑙掕壊:TRUE=浠呭彲鏀规潈闄愪笉鍙垹闄?;
COMMENT ON COLUMN roles.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN roles.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN roles.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN roles.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN roles.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN roles.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN roles.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

COMMENT ON TABLE role_permissions IS '瑙掕壊涓庢潈闄愮偣鐨勬巿浜堝叧绯?鏉冮檺鐮佹敞鍐岃〃鍦ㄤ唬鐮佸唴)';
COMMENT ON COLUMN role_permissions.role_id IS '瑙掕壊 ID(roles.id)';
COMMENT ON COLUMN role_permissions.permission IS '鏉冮檺鐮?濡?users.write(瑙?internal/auth/rbac.go)';
COMMENT ON COLUMN role_permissions.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN role_permissions.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN role_permissions.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN role_permissions.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN role_permissions.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN role_permissions.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN role_permissions.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

COMMENT ON TABLE user_roles IS '鐢ㄦ埛涓庤鑹茬殑缁戝畾鍏崇郴(鍩熺骇缁戝畾瀹炵幇鏁版嵁鑼冨洿闅旂)';
COMMENT ON COLUMN user_roles.user_id IS '鐢ㄦ埛 ID(users.id)';
COMMENT ON COLUMN user_roles.role_id IS '瑙掕壊 ID(roles.id)';
COMMENT ON COLUMN user_roles.domain_id IS '浣滅敤鍩?0=鍏ㄥ眬鐢熸晥,闈?0=浠呭璇ュ煙鐢熸晥';
COMMENT ON COLUMN user_roles.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN user_roles.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN user_roles.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN user_roles.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN user_roles.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN user_roles.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN user_roles.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 022_mail_review.sql
-- -------------------------
-- 022_mail_review.sql:閭欢瀹℃煡瀹¤(绠＄悊鍛樻煡鐪嬬敤鎴烽偖浠舵椂寮哄埗鐣欑棔)銆?
-- 杩藉姞鍨嬪璁¤〃:鍙叆涓嶅垹,璞佸厤 is_deleted 杩囨护(AGENTS.md 搂3.1 璞佸厤,鍚?login_audit)銆?

CREATE TABLE IF NOT EXISTS mail_review_audit (
    id             BIGSERIAL PRIMARY KEY,
    admin_user_id  BIGINT      NOT NULL REFERENCES users(id), -- 瀹℃煡绠＄悊鍛?
    target_user_id BIGINT      NOT NULL REFERENCES users(id), -- 琚鏌ョ敤鎴?
    mail_id        BIGINT      NOT NULL DEFAULT 0,            -- 鐩爣閭欢(鍒楄〃鍔ㄤ綔涓?0)
    action         TEXT        NOT NULL,                      -- list(鍒楄〃) / read(璇诲唴瀹?
    reason         TEXT        NOT NULL DEFAULT '',           -- 瀹℃煡鍘熷洜(鍙€?
    created_by     BIGINT      NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     BIGINT      NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted     BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by     BIGINT      NOT NULL DEFAULT 0,
    deleted_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_mail_review_created ON mail_review_audit(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_mail_review_target ON mail_review_audit(target_user_id, created_at DESC);

COMMENT ON TABLE mail_review_audit IS '閭欢瀹℃煡瀹¤:绠＄悊鍛樻煡鐪嬬敤鎴烽偖浠剁殑鍏ㄩ儴琛屼负鐣欑棔(杩藉姞鍨?鍙叆涓嶅垹)';
COMMENT ON COLUMN mail_review_audit.admin_user_id IS '瀹℃煡绠＄悊鍛?users.id)';
COMMENT ON COLUMN mail_review_audit.target_user_id IS '琚鏌ョ敤鎴?users.id)';
COMMENT ON COLUMN mail_review_audit.mail_id IS '鐩爣閭欢(mail_messages.id;鍒楄〃鍔ㄤ綔涓?0)';
COMMENT ON COLUMN mail_review_audit.action IS '瀹℃煡鍔ㄤ綔:list=鏌ョ湅閭欢鍒楄〃,read=璇诲彇閭欢鍐呭';
COMMENT ON COLUMN mail_review_audit.reason IS '瀹℃煡鍘熷洜(绠＄悊鍛樺彲閫夊～鍐?';
COMMENT ON COLUMN mail_review_audit.created_by IS '鍒涘缓浜?users.id;瀹¤鎭掍负绯荤粺鍐欏叆)';
COMMENT ON COLUMN mail_review_audit.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_review_audit.updated_by IS '淇敼浜?users.id;杩藉姞鍨嬭〃,璞佸厤杞垹杩囨护)';
COMMENT ON COLUMN mail_review_audit.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_review_audit.is_deleted IS '鏄惁鍒犻櫎(淇濈暀瀛楁;瀹¤鏃ュ織鍙拷鍔?涓嶅仛杞垹杩囨护)';
COMMENT ON COLUMN mail_review_audit.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN mail_review_audit.deleted_at IS '鍒犻櫎鏃堕棿(NULL=鏈垹闄?';

-- -------------------------
-- 023_contacts_ext.sql
-- -------------------------
-- 023_contacts_ext.sql:閫氳褰曟墿灞曞瓧娈?V5 璺嚎鍥?銆?

ALTER TABLE contacts ADD COLUMN IF NOT EXISTS phone   TEXT NOT NULL DEFAULT '';
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS company TEXT NOT NULL DEFAULT '';
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS note    TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN contacts.phone IS '鑱旂郴鐢佃瘽';
COMMENT ON COLUMN contacts.company IS '鍏徃/缁勭粐';
COMMENT ON COLUMN contacts.note IS '澶囨敞';

-- -------------------------
-- 024_calendar_remind.sql
-- -------------------------
-- 024_calendar_remind.sql:鏃ュ巻浜嬩欢鎻愰啋(V5 璺嚎鍥?銆?
-- remind_minutes:鎻愬墠鎻愰啋鍒嗛挓鏁?0=涓嶆彁閱?;reminded_at:鏈€杩戜竴娆℃彁閱掓椂闂?闃查噸澶嶆帹閫?銆?

ALTER TABLE calendar_events ADD COLUMN IF NOT EXISTS remind_minutes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE calendar_events ADD COLUMN IF NOT EXISTS reminded_at TIMESTAMPTZ;

COMMENT ON COLUMN calendar_events.remind_minutes IS '鎻愬墠鎻愰啋鍒嗛挓鏁?0=涓嶆彁閱?';
COMMENT ON COLUMN calendar_events.reminded_at IS '鏈€杩戜竴娆℃彁閱掓帹閫佹椂闂?闃查噸澶嶆彁閱?浜嬩欢鍙樻洿鍚庨噸缃负 NULL)';

CREATE INDEX IF NOT EXISTS idx_calendar_remind_due ON calendar_events (start_at) WHERE remind_minutes > 0 AND reminded_at IS NULL AND NOT is_deleted;

-- -------------------------
-- 025_signatures.sql
-- -------------------------
-- 025_signatures.sql:閭欢绛惧悕绠＄悊(V6 璺嚎鍥?銆?
-- 澶氱鍚?CRUD;鍒嗗埆鎸囧畾鏂伴偖浠?鍥炲杞彂鐨勯粯璁ょ鍚嶃€?

CREATE TABLE IF NOT EXISTS signatures (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT      NOT NULL,
    name            TEXT        NOT NULL DEFAULT '榛樿绛惧悕',
    html            TEXT        NOT NULL DEFAULT '',   -- 瀵屾枃鏈鍚?绾枃鏈粠 HTML 娲剧敓)
    is_default_new  BOOLEAN     NOT NULL DEFAULT FALSE, -- 鏂伴偖浠堕粯璁?
    is_default_reply BOOLEAN    NOT NULL DEFAULT FALSE, -- 鍥炲/杞彂榛樿
    created_by      BIGINT      NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      BIGINT      NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted      BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by      BIGINT      NOT NULL DEFAULT 0,
    deleted_at      TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_signatures_user ON signatures (user_id) WHERE NOT is_deleted;

COMMENT ON TABLE signatures IS '鐢ㄦ埛閭欢绛惧悕(澶氱鍚?鎸夊満鏅€夋嫨榛樿)';
COMMENT ON COLUMN signatures.user_id IS '鎵€灞炵敤鎴?users.id)';
COMMENT ON COLUMN signatures.name IS '绛惧悕鍚嶇О';
COMMENT ON COLUMN signatures.html IS '绛惧悕 HTML 鍐呭(鍙戦€佹椂杩藉姞鍒版鏂?绾枃鏈敱 mailparse 娲剧敓)';
COMMENT ON COLUMN signatures.is_default_new IS '鏄惁涓烘柊閭欢榛樿绛惧悕';
COMMENT ON COLUMN signatures.is_default_reply IS '鏄惁涓哄洖澶?杞彂榛樿绛惧悕';
COMMENT ON COLUMN signatures.created_by IS '鍒涘缓浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN signatures.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN signatures.updated_by IS '淇敼浜?users.id;0=绯荤粺鑷姩)';
COMMENT ON COLUMN signatures.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN signatures.is_deleted IS '鏄惁鍒犻櫎';
COMMENT ON COLUMN signatures.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN signatures.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 026_mail_receipt.sql
-- -------------------------
-- 026_mail_receipt.sql:宸茶鍥炴墽(V6 璺嚎鍥?銆?
-- receipt_requested:鏀朵欢渚ф爣璁?鍘熼偖浠惰姹傚凡璇诲洖鎵?;receipt_received:鍙戜欢渚ф爣璁?宸叉敹鍒板洖鎵?銆?

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS receipt_requested BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS receipt_received BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_messages.receipt_requested IS '鍙戜欢鏂硅姹傚凡璇诲洖鎵?鎼哄甫 Disposition-Notification-To 澶?';
COMMENT ON COLUMN mail_messages.receipt_received IS '宸叉敹鍒拌閭欢鐨勫凡璇诲洖鎵?鏈郴缁熷洖鎵х粡 X-Mawt-Receipt 璇嗗埆)';

-- -------------------------
-- 027_mail_filters_ext.sql
-- -------------------------
-- 027_mail_filters_ext.sql:杩囨护瑙勫垯澧炲己(V6 璺嚎鍥?銆?
-- action 鏂板 move(绉诲姩鍒拌嚜瀹氫箟/鍐呯疆鏂囦欢澶?,folder 涓虹Щ鍔ㄧ洰鏍囥€?

ALTER TABLE mail_filters ADD COLUMN IF NOT EXISTS folder TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN mail_filters.folder IS 'move 鍔ㄤ綔鐨勭洰鏍囨枃浠跺す(鍐呯疆鏂囦欢澶规垨鐢ㄦ埛鑷畾涔夋枃浠跺す)';

-- -------------------------
-- 028_contact_groups.sql
-- -------------------------
-- 028_contact_groups.sql:涓汉鑱旂郴浜虹粍(V6 璺嚎鍥?銆?
-- 鍖哄埆浜庣鐞嗙閭欢缁?mailing list):浠呬釜浜虹淮搴︾殑鑱旂郴浜哄垎缁?鍐欎俊鏀朵欢浜哄彲鐩存帴閫夌粍灞曞紑銆?

CREATE TABLE IF NOT EXISTS contact_groups (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    name        TEXT        NOT NULL,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_contact_groups_user_name ON contact_groups (user_id, name) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS contact_group_members (
    id          BIGSERIAL PRIMARY KEY,
    group_id    BIGINT      NOT NULL REFERENCES contact_groups(id) ON DELETE CASCADE,
    contact_id  BIGINT      NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_contact_group_members ON contact_group_members (group_id, contact_id) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_contact_group_members_contact ON contact_group_members (contact_id) WHERE NOT is_deleted;

COMMENT ON TABLE contact_groups IS '涓汉鑱旂郴浜虹粍(浠呯粍缁囪仈绯讳汉,闈為偖浠剁粍)';
COMMENT ON COLUMN contact_groups.user_id IS '鎵€灞炵敤鎴?users.id)';
COMMENT ON COLUMN contact_groups.name IS '鍒嗙粍鍚嶇О';
COMMENT ON TABLE contact_group_members IS '鑱旂郴浜虹粍鎴愬憳鍏宠仈';
COMMENT ON COLUMN contact_group_members.group_id IS '鍒嗙粍 id(contact_groups.id)';
COMMENT ON COLUMN contact_group_members.contact_id IS '鑱旂郴浜?id(contacts.id)';

-- -------------------------
-- 029_tasks.sql
-- -------------------------
-- 029_tasks.sql:寰呭姙浠诲姟(V6 璺嚎鍥?銆?

CREATE TABLE IF NOT EXISTS tasks (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    title       TEXT        NOT NULL,
    due_at      TIMESTAMPTZ,
    done        BOOLEAN     NOT NULL DEFAULT FALSE,
    mail_ref    BIGINT      NOT NULL DEFAULT 0, -- 鍏宠仈閭欢 id(閭欢璇︽儏銆岃涓哄緟鍔炪€嶆椂璁板綍,0=鏃?
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_tasks_user_due ON tasks (user_id, due_at) WHERE NOT is_deleted AND NOT done;

COMMENT ON TABLE tasks IS '鐢ㄦ埛寰呭姙浠诲姟(閭欢璇︽儏鍙竴閿涓哄緟鍔?';
COMMENT ON COLUMN tasks.user_id IS '鎵€灞炵敤鎴?users.id)';
COMMENT ON COLUMN tasks.title IS '浠诲姟鍐呭';
COMMENT ON COLUMN tasks.due_at IS '鎴鏃堕棿(鍙负绌?';
COMMENT ON COLUMN tasks.done IS '鏄惁宸插畬鎴?;
COMMENT ON COLUMN tasks.mail_ref IS '鍏宠仈閭欢 id(0=鏃犲叧鑱?';

-- -------------------------
-- 030_saved_searches.sql
-- -------------------------
-- 030_saved_searches.sql:淇濆瓨鐨勬悳绱?V7 璺嚎鍥?銆?
-- 瀛樺偍鎼滅储鍏抽敭瀛椾笌绛涢€夋潯浠?JSON),璐︽埛鏍戝揩鎹峰叆鍙ｄ竴閿鐜般€?

CREATE TABLE IF NOT EXISTS saved_searches (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    name        TEXT        NOT NULL,
    query       TEXT        NOT NULL, -- 鎼滅储鏉′欢 JSON:{"q":...,"from":...,"to":...,"since":...,"before":...,"has_attach":...,"folder":...}
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_saved_searches_user ON saved_searches (user_id) WHERE NOT is_deleted;
CREATE UNIQUE INDEX IF NOT EXISTS uq_saved_searches_user_name ON saved_searches (user_id, name) WHERE NOT is_deleted;

COMMENT ON TABLE saved_searches IS '鐢ㄦ埛淇濆瓨鐨勬悳绱?鍏抽敭瀛?绛涢€夋潯浠?';
COMMENT ON COLUMN saved_searches.user_id IS '鎵€灞炵敤鎴?users.id)';
COMMENT ON COLUMN saved_searches.name IS '淇濆瓨鍚嶇О';
COMMENT ON COLUMN saved_searches.query IS '鎼滅储鏉′欢 JSON(涓?/search 鏌ヨ鍙傛暟涓€鑷?';

-- -------------------------
-- 031_contacts_birthday.sql
-- -------------------------
-- 031_contacts_birthday.sql:鑱旂郴浜虹敓鏃?V7 璺嚎鍥?銆?
-- 鏃ュ巻椤靛彔鍔犲彧璇荤敓鏃ヤ簨浠跺眰(骞村害閲嶅)銆?

ALTER TABLE contacts ADD COLUMN IF NOT EXISTS birthday DATE;

COMMENT ON COLUMN contacts.birthday IS '鐢熸棩(鏃ユ湡,鏃ュ巻鍙犲姞骞村害閲嶅浜嬩欢)';

-- -------------------------
-- 032_notes.sql
-- -------------------------
-- 032_notes.sql:绗旇(V7 璺嚎鍥?銆?

CREATE TABLE IF NOT EXISTS notes (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    title       TEXT        NOT NULL DEFAULT '',
    body        TEXT        NOT NULL DEFAULT '',
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_notes_user ON notes (user_id, updated_at DESC) WHERE NOT is_deleted;

COMMENT ON TABLE notes IS '鐢ㄦ埛绗旇(杞婚噺渚跨)';
COMMENT ON COLUMN notes.user_id IS '鎵€灞炵敤鎴?users.id)';
COMMENT ON COLUMN notes.title IS '绗旇鏍囬(鍙负绌?鍙栨鏂囬琛?';
COMMENT ON COLUMN notes.body IS '绗旇鍐呭(绾枃鏈?杞婚噺 HTML)';

-- -------------------------
-- 033_cloud_files.sql
-- -------------------------
-- 033_cloud_files.sql:浜戦檮浠?V7 璺嚎鍥?銆?
-- 绐佺牬 SMTP 25MB 闄勪欢闄愬埗:澶ф枃浠跺瓨鐙珛鐩綍,閭欢姝ｆ枃鎻掑叆甯︿护鐗岀殑杩囨湡涓嬭浇閾炬帴銆?

CREATE TABLE IF NOT EXISTS cloud_files (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT      NOT NULL,
    filename       TEXT        NOT NULL,
    content_type   TEXT        NOT NULL DEFAULT 'application/octet-stream',
    size_bytes     BIGINT      NOT NULL DEFAULT 0,
    storage_rel    TEXT        NOT NULL, -- cloud/<name>,鐩稿瀛樺偍鏍?
    token_hash     TEXT        NOT NULL, -- 涓嬭浇浠ょ墝 sha256(鍗佸叚杩涘埗)
    expires_at     TIMESTAMPTZ NOT NULL, -- 杩囨湡鏃堕棿(榛樿 30 澶?
    download_count BIGINT      NOT NULL DEFAULT 0,
    created_by     BIGINT      NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     BIGINT      NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted     BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by     BIGINT      NOT NULL DEFAULT 0,
    deleted_at     TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_cloud_files_token ON cloud_files (token_hash);
CREATE INDEX IF NOT EXISTS idx_cloud_files_expire ON cloud_files (expires_at) WHERE NOT is_deleted;

COMMENT ON TABLE cloud_files IS '浜戦檮浠?澶ф枃浠剁嫭绔嬪瓨鍌?杩囨湡閾炬帴涓嬭浇)';
COMMENT ON COLUMN cloud_files.user_id IS '涓婁紶鑰?users.id)';
COMMENT ON COLUMN cloud_files.filename IS '鍘熷鏂囦欢鍚?;
COMMENT ON COLUMN cloud_files.content_type IS 'MIME 绫诲瀷';
COMMENT ON COLUMN cloud_files.size_bytes IS '鏂囦欢澶у皬(瀛楄妭)';
COMMENT ON COLUMN cloud_files.storage_rel IS '瀛樺偍鐩稿璺緞(cloud/<name>)';
COMMENT ON COLUMN cloud_files.token_hash IS '涓嬭浇浠ょ墝 sha256(鍗佸叚杩涘埗),閾炬帴鍚槑鏂囦护鐗?;
COMMENT ON COLUMN cloud_files.expires_at IS '杩囨湡鏃堕棿(杩囨湡鍚庨摼鎺ュけ鏁堝苟鐢卞畾鏃朵换鍔℃竻鐞?';
COMMENT ON COLUMN cloud_files.download_count IS '涓嬭浇娆℃暟缁熻';

-- -------------------------
-- 034_mail_invites.sql
-- -------------------------
-- 034_mail_invites.sql:浼氳閭€璇?V7 璺嚎鍥?銆?
-- mail_messages 璁板綍閭€璇锋爣璇?闃呰椤靛睍绀恒€屾帴鍙?鏆傚畾/鎷掔粷銆嶆搷浣滄潯銆?

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS invite_uid TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS invite_organizer TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN mail_messages.invite_uid IS '浼氳閭€璇?UID(text/calendar METHOD:REQUEST 瑙ｆ瀽,绌?闈為個璇?';
COMMENT ON COLUMN mail_messages.invite_organizer IS '閭€璇峰彂璧蜂汉閭(渚涘洖澶嶅洖鎵?';

-- -------------------------
-- 035_mail_features.sql
-- -------------------------
-- 035_mail_features.sql:閭欢鍔熻兘澧炲己(閲嶈搴?绋嶅悗鎻愰啋/浼氳瘽闈欓煶銆佹爣绛剧郴缁熴€侀偖浠舵ā鏉裤€佺敤鎴峰亸濂芥墿灞?銆?

-- 1) mail_messages:閲嶈搴︺€佺◢鍚庢彁閱掋€佷細璇濋潤闊?
ALTER TABLE mail_messages
    ADD COLUMN IF NOT EXISTS important    BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS snooze_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS muted       BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_messages.important IS '閲嶈搴︽爣璁?鐢ㄦ埛鎵嬪姩鏍囪鐨勯珮浼樺厛绾ч偖浠?';
COMMENT ON COLUMN mail_messages.snooze_until IS '绋嶅悗鎻愰啋鏃堕棿(NULL=鏈缃?鍒扮偣鍚庨偖浠堕噸鏂板嚭鐜板湪鍘熸枃浠跺す)';
COMMENT ON COLUMN mail_messages.muted IS '浼氳瘽闈欓煶:TRUE=璇ヤ細璇濈殑鏂伴偖浠朵笉鍐嶈Е鍙戞柊閭欢閫氱煡';

-- 2) user_prefs:鎾ら攢鍙戦€?杩滅▼鍥剧墖/鍒楄〃瀵嗗害/鍥炲鍓嶇紑/鍨冨溇绠辨竻鐞?瀹归噺棰勮/缂栬緫鍣ㄥ瓧鍙?
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS undo_send_seconds    INT     NOT NULL DEFAULT 10,
    ADD COLUMN IF NOT EXISTS load_remote_images   BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS list_density         TEXT    NOT NULL DEFAULT 'compact',
    ADD COLUMN IF NOT EXISTS reply_prefix         TEXT    NOT NULL DEFAULT 'language',
    ADD COLUMN IF NOT EXISTS trash_auto_purge_days INT    NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS quota_warn_percent   INT     NOT NULL DEFAULT 90,
    ADD COLUMN IF NOT EXISTS compose_font_size    INT     NOT NULL DEFAULT 14;

COMMENT ON COLUMN user_prefs.undo_send_seconds IS '鍙戦€佹挙閿€绐楀彛(绉?:0=绂佺敤;鍙戦€佸悗鍦ㄨ鏃堕暱鍐呭彲鎾ゅ洖';
COMMENT ON COLUMN user_prefs.load_remote_images IS '鏄惁鑷姩鍔犺浇閭欢涓殑杩滅▼鍥剧墖(FALSE=榛樿鎷︽埅,鐐瑰嚮鍚庢寜闇€鍔犺浇)';
COMMENT ON COLUMN user_prefs.list_density IS '閭欢鍒楄〃瀵嗗害:compact=绱у噾,comfortable=鑸掗€?;
COMMENT ON COLUMN user_prefs.reply_prefix IS '鍥炲/杞彂涓婚鍓嶇紑:language=璺熼殢鐣岄潰璇█,text=鍥炲/杞彂,code=Re:/Fw:';
COMMENT ON COLUMN user_prefs.trash_auto_purge_days IS '鍨冨溇绠辫嚜鍔ㄦ竻鐞嗗ぉ鏁?0=绂佺敤;瓒呰繃璇ュぉ鏁扮殑鍨冨溇绠遍偖浠惰嚜鍔ㄧ墿鐞嗗垹闄?';
COMMENT ON COLUMN user_prefs.quota_warn_percent IS '瀹归噺棰勮闃堝€肩櫨鍒嗘瘮(鐢ㄩ噺瓒呰繃鏃跺墠绔樉绀鸿绀?';
COMMENT ON COLUMN user_prefs.compose_font_size IS '鍐欎俊缂栬緫鍣ㄩ粯璁ゅ瓧鍙?px)';

-- 3) mail_labels:鐢ㄦ埛鏍囩(宸︿晶鏍忋€屾爣绛俱€嶅垎缁勫睍绀?
CREATE TABLE IF NOT EXISTS mail_labels (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    color       TEXT    NOT NULL DEFAULT '#3b82f6',
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
-- 杞垹闄ゅ吋瀹?鍚屽悕鏍囩鍙噸寤?
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_labels_user_name
    ON mail_labels(user_id, lower(name)) WHERE NOT is_deleted;

-- 4) mail_label_links:閭欢-鏍囩鍏宠仈
CREATE TABLE IF NOT EXISTS mail_label_links (
    id          BIGSERIAL PRIMARY KEY,
    mail_id     BIGINT  NOT NULL REFERENCES mail_messages(id) ON DELETE CASCADE,
    label_id    BIGINT  NOT NULL REFERENCES mail_labels(id) ON DELETE CASCADE,
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_label_links_pair
    ON mail_label_links(mail_id, label_id) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_label_links_label
    ON mail_label_links(label_id) WHERE NOT is_deleted;

-- 5) mail_templates:鍐欎俊妯℃澘(鍙充晶闈㈡澘銆屾ā鏉裤€嶆爣绛鹃〉)
CREATE TABLE IF NOT EXISTS mail_templates (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    subject     TEXT    NOT NULL DEFAULT '',
    body        TEXT    NOT NULL DEFAULT '',
    html        TEXT    NOT NULL DEFAULT '',
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_templates_user_name
    ON mail_templates(user_id, lower(name)) WHERE NOT is_deleted;

-- 琛ㄦ敞閲?
COMMENT ON TABLE mail_labels IS '鐢ㄦ埛閭欢鏍囩(鍙粰閭欢鎵撳涓爣绛?宸︿晶鏍忔寜鏍囩鍒嗙粍灞曠ず)';
COMMENT ON TABLE mail_label_links IS '閭欢涓庢爣绛剧殑澶氬澶氬叧鑱?;
COMMENT ON TABLE mail_templates IS '鍐欎俊妯℃澘(涓婚+姝ｆ枃+HTML 姝ｆ枃)';

-- -------------------------
-- 036_account_security.sql
-- -------------------------
-- 036_account_security.sql:浼氳瘽绠＄悊銆?FA 鎭㈠鐮併€佽繃婊よ鍒欐墿灞曘€?

-- 1) user_sessions:宸茬櫥褰曚細璇?鍒锋柊浠ょ墝钀藉簱,鏀寔璁惧鍒楄〃涓庤繙绋嬬櫥鍑?
CREATE TABLE IF NOT EXISTS user_sessions (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT    NOT NULL,               -- SHA-256(鍒锋柊浠ょ墝),涓嶅瓨鏄庢枃
    ip           TEXT    NOT NULL DEFAULT '',
    user_agent   TEXT    NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at   TIMESTAMPTZ,
    created_by   BIGINT  NOT NULL DEFAULT 0,
    updated_by   BIGINT  NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted   BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by   BIGINT  NOT NULL DEFAULT 0,
    deleted_at   TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_sessions_token ON user_sessions(token_hash);
CREATE INDEX IF NOT EXISTS idx_user_sessions_user ON user_sessions(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE user_sessions IS '宸茬櫥褰曚細璇濊褰?鍒锋柊浠ょ墝鍝堝笇,渚涜澶囧垪琛?杩滅▼鐧诲嚭)';
COMMENT ON COLUMN user_sessions.token_hash IS '鍒锋柊浠ょ墝鐨?SHA-256 鍝堝笇';
COMMENT ON COLUMN user_sessions.ip IS '鐧诲綍鏉ユ簮 IP';
COMMENT ON COLUMN user_sessions.user_agent IS '鐧诲綍璁惧 UA(璁惧鍒楄〃灞曠ず)';
COMMENT ON COLUMN user_sessions.last_seen_at IS '鏈€杩戞椿鍔ㄦ椂闂?;
COMMENT ON COLUMN user_sessions.revoked_at IS '鐧诲嚭/鎾ら攢鏃堕棿(NULL=娲昏穬)';

-- 2) users:2FA 鎭㈠鐮?瀛樺搱甯?涓€娆℃€т娇鐢?
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS recovery_codes TEXT[] NOT NULL DEFAULT '{}';

COMMENT ON COLUMN users.recovery_codes IS '2FA 鎭㈠鐮佸搱甯屽垪琛?涓€娆℃€т娇鐢?鐢熸垚鍚庝粎灞曠ず涓€娆?';

-- 3) mail_filters:杩囨护鏉′欢涓庡姩浣滄墿灞?
ALTER TABLE mail_filters
    ADD COLUMN IF NOT EXISTS value TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN mail_filters.value IS '鎵╁睍鍔ㄤ綔鍙傛暟:move=鐩爣鏂囦欢澶?涓?folder 鍏煎),label=鏍囩 id,snooze=鍒嗛挓鏁?;

-- -------------------------
-- 037_external_share.sql
-- -------------------------
-- 037_external_share.sql:澶栭儴閭鑱氬悎浠ｆ敹涓庢棩鍘嗗叡浜€?

-- 1) external_accounts:澶栭儴閭璐﹀彿(POP3/IMAP 浠ｆ敹,瀵嗙爜 AES-GCM 鍔犲瘑瀛樺偍)
CREATE TABLE IF NOT EXISTS external_accounts (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider      TEXT    NOT NULL DEFAULT 'other',   -- pop3 / imap / other
    host          TEXT    NOT NULL,
    port          INT     NOT NULL DEFAULT 110,
    use_tls       BOOLEAN NOT NULL DEFAULT TRUE,      -- POP3S/IMAPS 鎴?STARTTLS(鐢卞疄鐜伴€夋嫨)
    username      TEXT    NOT NULL,
    password_enc  TEXT    NOT NULL,                   -- AES-GCM 瀵嗘枃(base64),瀵嗛挜娲剧敓鑷?JWT secret
    enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    folder        TEXT    NOT NULL DEFAULT 'inbox',   -- 浠ｆ敹閭欢钀藉叆鐨勬湰鍦版枃浠跺す
    last_fetch_at TIMESTAMPTZ,
    last_error    TEXT    NOT NULL DEFAULT '',
    created_by    BIGINT  NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by    BIGINT  NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted    BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by    BIGINT  NOT NULL DEFAULT 0,
    deleted_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_external_accounts_user
    ON external_accounts(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE external_accounts IS '澶栭儴閭璐﹀彿(POP3/IMAP 浠ｆ敹鑱氬悎,瀵嗙爜鍔犲瘑瀛樺偍)';
COMMENT ON COLUMN external_accounts.provider IS '鍗忚绫诲瀷:pop3/imap/other';
COMMENT ON COLUMN external_accounts.password_enc IS '瀵嗙爜 AES-GCM 瀵嗘枃(base64),瀵嗛挜鐢辨湇鍔＄ JWT secret 娲剧敓';
COMMENT ON COLUMN external_accounts.enabled IS '鏄惁鍚敤鑷姩浠ｆ敹(鎵嬪姩鎷夊彇涓嶅彈姝ら檺鍒?';
COMMENT ON COLUMN external_accounts.folder IS '浠ｆ敹閭欢钀藉叆鐨勬湰鍦版枃浠跺す(榛樿鏀朵欢绠?';
COMMENT ON COLUMN external_accounts.last_fetch_at IS '鏈€杩戜竴娆℃媺鍙栨椂闂?;
COMMENT ON COLUMN external_accounts.last_error IS '鏈€杩戜竴娆℃媺鍙栧け璐ュ師鍥?;

-- 2) calendar_shares:鏃ュ巻鍏变韩(鍏变韩鏃ュ巻涓轰釜浜烘棩鍘?鎸夌敤鎴风淮搴﹀叡浜?
CREATE TABLE IF NOT EXISTS calendar_shares (
    id          BIGSERIAL PRIMARY KEY,
    owner_id    BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 鏃ュ巻灞炰富
    sharee_id   BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 琚叡浜敤鎴?
    perm        TEXT    NOT NULL DEFAULT 'read',   -- read / write
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_calendar_shares_pair
    ON calendar_shares(owner_id, sharee_id) WHERE NOT is_deleted;

COMMENT ON TABLE calendar_shares IS '鏃ュ巻鍏变韩鍏崇郴(灞炰富鎶婁釜浜烘棩鍘嗗叡浜粰鍏朵粬鐢ㄦ埛)';
COMMENT ON COLUMN calendar_shares.perm IS '鏉冮檺:read=鍙,write=鍙紪杈?;

-- -------------------------
-- 038_delegation.sql
-- -------------------------
-- 038_delegation.sql:濮旀墭璁块棶(琚巿鏉冧汉浠ュ彧璇昏瑙掕闂巿鏉冧汉鐨勯偖绠?銆?

CREATE TABLE IF NOT EXISTS delegations (
    id          BIGSERIAL PRIMARY KEY,
    grantor_id  BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 鎺堟潈浜?閭灞炰富)
    grantee_id  BIGINT  NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- 琚巿鏉冧汉
    perm        TEXT    NOT NULL DEFAULT 'read',   -- read(褰撳墠浠呭彧璇?
    expires_at  TIMESTAMPTZ,
    created_by  BIGINT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT  NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT  NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_delegations_pair
    ON delegations(grantor_id, grantee_id) WHERE NOT is_deleted;

COMMENT ON TABLE delegations IS '濮旀墭璁块棶鍏崇郴(琚巿鏉冧汉鍙彧璇绘煡鐪嬫巿鏉冧汉鐨勯偖浠?';
COMMENT ON COLUMN delegations.grantor_id IS '鎺堟潈浜?閭灞炰富)';
COMMENT ON COLUMN delegations.grantee_id IS '琚巿鏉冧汉';
COMMENT ON COLUMN delegations.perm IS '鏉冮檺:read=鍙鏌ョ湅閭欢';
COMMENT ON COLUMN delegations.expires_at IS '杩囨湡鏃堕棿(NULL=闀挎湡鏈夋晥)';

-- -------------------------
-- 039_profile_avatar.sql
-- -------------------------
-- 039_profile_avatar.sql:涓汉涓績(V8 瀹屽杽)銆?
-- 鐢ㄦ埛澶村儚浠ュ鎴风缂╁浘鍚庣殑 data URL 瀛樹簬鍋忓ソ琛?闅?/prefs 璇诲啓,涓嶆柊澧炵鐐广€?

ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS avatar TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN user_prefs.avatar IS '鐢ㄦ埛澶村儚(data URL,瀹㈡埛绔缉鑷?128px;绌轰覆=鏈缃?';

-- -------------------------
-- 040_appearance_prefs.sql
-- -------------------------
-- 040_appearance_prefs.sql:澶栬鍋忓ソ鏈嶅姟绔寔涔呭寲(V9 浼樺寲)銆?
-- 澶栬(涓婚妯″紡/閰嶈壊/瀛椾綋/鍦嗚)鍘熸湰鍙瓨娴忚鍣?localStorage,鐜板姞鍒楅殢 /prefs 鍚屾,澶氱涓€鑷淬€?
-- 绌轰覆=璇ョ浠庢湭淇濆瓨杩囧瑙?鍓嶇浠ュ叾鏈湴璁剧疆缁х画宸ヤ綔銆?

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS appearance_mode   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS appearance_accent TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS appearance_font   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS appearance_radius TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN user_prefs.appearance_mode IS '澶栬:涓婚妯″紡(light/dark/system;绌?鏈繚瀛樿繃)';
COMMENT ON COLUMN user_prefs.appearance_accent IS '澶栬:閰嶈壊涓婚(绌?鏈繚瀛樿繃)';
COMMENT ON COLUMN user_prefs.appearance_font IS '澶栬:鐣岄潰瀛椾綋(绌?鏈繚瀛樿繃)';
COMMENT ON COLUMN user_prefs.appearance_radius IS '澶栬:鍦嗚鏍峰紡(none/small/large;绌?鏈繚瀛樿繃)';

-- -------------------------
-- 041_user_prefs_ext.sql
-- -------------------------
-- 041: V8 涓€鏈?浜屾湡鍋忓ソ鎵╁睍 + 绛惧悕杞彂榛樿 + 妯℃澘鍦烘櫙榛樿
-- user_prefs 鏂板鍒?寮虹被鍨嬪亸濂?鍓嶇缁?/prefs 鍚堝苟淇濆瓨)
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS hide_sender_detail   BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS read_show_forward_detail BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS no_auto_load_attach  BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS quick_views_hidden   BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS quick_views          TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS task_remind_minutes  INT     NOT NULL DEFAULT 10;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS task_duration_minutes INT    NOT NULL DEFAULT 60;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS task_show_weeks      BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS task_week_start      TEXT    NOT NULL DEFAULT 'mon';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS delay_send_minutes   INT     NOT NULL DEFAULT 0;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS account_notes        TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS account_order        TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS account_calendar     TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS blacklist            TEXT    NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS lock_hash            TEXT    NOT NULL DEFAULT '';

COMMENT ON COLUMN user_prefs.hide_sender_detail IS '璇讳俊榛樿闅愯棌鍙戜欢浜哄湴鍧€(鍙嶈浆瀛樺偍,FALSE=灞曠ず)';
COMMENT ON COLUMN user_prefs.read_show_forward_detail IS '璇讳俊榛樿灞曠ず浠ｅ彂(Sender)淇℃伅璇︽儏';
COMMENT ON COLUMN user_prefs.no_auto_load_attach IS '涓嶈嚜鍔ㄥ姞杞介檮浠跺垪琛?鍙嶈浆瀛樺偍,FALSE=鑷姩鍔犺浇)';
COMMENT ON COLUMN user_prefs.quick_views_hidden IS '蹇嵎瑙嗗浘鍒嗙粍鏁翠綋闅愯棌';
COMMENT ON COLUMN user_prefs.quick_views IS '蹇嵎瑙嗗浘鏄剧ず椤?JSON 鏁扮粍(绌?鍏ㄩ儴)';
COMMENT ON COLUMN user_prefs.task_remind_minutes IS '寰呭姙榛樿鎻愰啋鏃堕棿(鍒嗛挓,0=涓嶆彁閱?';
COMMENT ON COLUMN user_prefs.task_duration_minutes IS '寰呭姙榛樿鏃堕暱(鍒嗛挓)';
COMMENT ON COLUMN user_prefs.task_show_weeks IS '寰呭姙/鏃ュ巻鏄剧ず鍛ㄦ暟';
COMMENT ON COLUMN user_prefs.task_week_start IS '涓€鍛ㄥ紑濮嬫棩 mon/sun';
COMMENT ON COLUMN user_prefs.delay_send_minutes IS '鍐欎俊榛樿寤惰繜鍙戦€佸垎閽熸暟(0=鍏抽棴)';
COMMENT ON COLUMN user_prefs.account_notes IS '璐︽埛澶囨敞鍚?JSON {key:name}';
COMMENT ON COLUMN user_prefs.account_order IS '澶栭儴璐︽埛鎺掑簭 JSON 鏁扮粍(id 瀛楃涓?';
COMMENT ON COLUMN user_prefs.account_calendar IS '姣忚处鎴锋棩鍘嗘湇鍔″紑鍏?JSON {key:bool}';
COMMENT ON COLUMN user_prefs.blacklist IS '榛戝悕鍗?JSON 鏁扮粍(鍦板潃/鍩熷悕)';
COMMENT ON COLUMN user_prefs.lock_hash IS '搴旂敤瀹夊叏閿?argon2id 鍝堝笇(绌?鏈閿?涓嶅澶栬繑鍥?';

-- 绛惧悕涓夊満鏅粯璁?鏂板杞彂榛樿
ALTER TABLE signatures ADD COLUMN IF NOT EXISTS is_default_forward BOOLEAN NOT NULL DEFAULT FALSE;
COMMENT ON COLUMN signatures.is_default_forward IS '杞彂閭欢榛樿绛惧悕';

-- 妯℃澘涓夊満鏅粯璁?
ALTER TABLE mail_templates ADD COLUMN IF NOT EXISTS default_new     BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE mail_templates ADD COLUMN IF NOT EXISTS default_reply   BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE mail_templates ADD COLUMN IF NOT EXISTS default_forward BOOLEAN NOT NULL DEFAULT FALSE;
COMMENT ON COLUMN mail_templates.default_new IS '鍐欐柊閭欢榛樿妯℃澘';
COMMENT ON COLUMN mail_templates.default_reply IS '鍥炲閭欢榛樿妯℃澘';
COMMENT ON COLUMN mail_templates.default_forward IS '杞彂閭欢榛樿妯℃澘';

-- -------------------------
-- 042_mail_external_source.sql
-- -------------------------
-- 042: 閭欢澶栭儴鏉ユ簮鏍囪(澶氳处鎴疯仛鍚?
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS external_account_id BIGINT NULL REFERENCES external_accounts(id);

CREATE INDEX IF NOT EXISTS idx_mail_external
    ON mail_messages(user_id, external_account_id)
    WHERE external_account_id IS NOT NULL AND NOT is_deleted;

COMMENT ON COLUMN mail_messages.external_account_id IS '澶栭儴璐﹀彿鏉ユ簮(POP3/IMAP 浠ｆ敹鏍囪,NULL=鏈湴閭欢)';

-- -------------------------
-- 043_list_enhancements.sql
-- -------------------------
-- 043_list_enhancements.sql:鍒楄〃澧炲己(V8 G鈥揓 缁勮鍒?:鏍囩鍒嗙粍銆侀檮浠跺悕绱㈠紩銆佸緟鍔炵疆椤躲€?

-- 1) 鏍囩鍒嗙粍(J37):mail_labels 鍒嗙粍瀛楁(绌轰覆=鏈垎缁?
ALTER TABLE mail_labels ADD COLUMN IF NOT EXISTS label_group TEXT NOT NULL DEFAULT '';
COMMENT ON COLUMN mail_labels.label_group IS '鏍囩鍒嗙粍鍚?绌?鏈垎缁?渚ф爮鎸?绫诲瀷/椤圭洰/杩涘害/浼樺厛绾?绛夊垎缁勫睍绀?';

-- 2) 闄勪欢鍚嶇储寮?H25):鏀寔鎸夐檮浠跺悕鍏抽敭璇嶆悳绱?
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS attachment_names TEXT NOT NULL DEFAULT '';
COMMENT ON COLUMN mail_messages.attachment_names IS '闄勪欢鏂囦欢鍚嶅垪琛?| 鍒嗛殧,鍏ュ簱鏃跺啓鍏?渚涢檮浠跺叧閿瘝鎼滅储)';

-- 3) 寰呭姙缃《(I30):缃《寰呭姙鍦ㄥ緟鍔炶鍥炬帓鏈€鍓?
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS pinned BOOLEAN NOT NULL DEFAULT FALSE;
COMMENT ON COLUMN tasks.pinned IS '缃《寰呭姙(閭欢涓婁笅鏂囨爣涓哄緟鍔炲悗鑷姩缃《)';

-- -------------------------
-- 044_registration_templates.sql
-- -------------------------
-- 044_registration_templates.sql:寮€鏀炬敞鍐?浜烘満楠岃瘉璁剧疆銆侀€氱煡閭欢妯℃澘銆佹敞鍐岄偖绠遍獙璇佺爜銆?

-- ---------------------------------------------------------------------------
-- 绯荤粺璁剧疆(閿€?鍊间负 JSONB;娉ㄥ唽璁剧疆/浜烘満楠岃瘉绛夌鐞嗙鍏ㄥ眬寮€鍏?
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS system_settings (
    key         TEXT PRIMARY KEY,
    value       JSONB NOT NULL DEFAULT '{}',
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- ---------------------------------------------------------------------------
-- 閫氱煡閭欢妯℃澘(鎸?浜嬩欢脳璇█ 鑷畾涔変富棰樹笌 HTML;鏈嚜瀹氫箟鏃朵娇鐢ㄤ唬鐮佸唴瀹樻柟榛樿)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS email_templates (
    id          BIGSERIAL PRIMARY KEY,
    event       TEXT NOT NULL,               -- 浜嬩欢鐮?password_reset / verify_email / welcome
    language    TEXT NOT NULL,               -- 璇█鐮?zh / en
    subject     TEXT NOT NULL DEFAULT '',    -- 涓婚妯℃澘,鏀寔 {{var}} 鍙橀噺
    html        TEXT NOT NULL DEFAULT '',    -- HTML 妯℃澘,鏀寔 {{var}} 鍙橀噺
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- 杞垹闄ょ害瀹?涓氬姟鍞竴绾︽潫鏀逛负閮ㄥ垎绱㈠紩,杞垹鍚庡彲閲嶅缓鍚屼簨浠跺悓璇█妯℃澘
CREATE UNIQUE INDEX IF NOT EXISTS uq_email_templates_event_lang
    ON email_templates(event, language) WHERE NOT is_deleted;

-- ---------------------------------------------------------------------------
-- 娉ㄥ唽閭楠岃瘉鐮?杩藉姞鍨嬬煭鍛借褰?鐢熷懡鍛ㄦ湡鐢?used_at/expires_at 椹卞姩,
-- 涓嶅仛 is_deleted 杩囨护,AGENTS.md 搂3.1 璞佸厤,鍚?password_reset_tokens)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS email_verify_codes (
    id          BIGSERIAL PRIMARY KEY,
    email       TEXT NOT NULL,
    code_hash   TEXT NOT NULL,               -- SHA-256(楠岃瘉鐮?,涓嶅瓨鏄庢枃
    purpose     TEXT NOT NULL DEFAULT 'register',
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_verify_codes_email ON email_verify_codes(email, purpose, expires_at);

-- ---------------------------------------------------------------------------
-- 娉ㄩ噴
-- ---------------------------------------------------------------------------
COMMENT ON TABLE system_settings IS '绯荤粺璁剧疆:绠＄悊绔叏灞€寮€鍏充笌绛栫暐(閿€?JSONB)';
COMMENT ON COLUMN system_settings.key IS '璁剧疆閿?濡?registration / captcha';
COMMENT ON COLUMN system_settings.value IS '璁剧疆鍊?JSONB),缁撴瀯鐢变唬鐮佺害瀹?;
COMMENT ON COLUMN system_settings.created_by IS '鍒涘缓浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN system_settings.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN system_settings.updated_by IS '淇敼浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN system_settings.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN system_settings.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN system_settings.deleted_by IS '鍒犻櫎浜?users.id;0 琛ㄧず绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN system_settings.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

COMMENT ON TABLE email_templates IS '閫氱煡閭欢妯℃澘:鎸変簨浠朵笌璇█鑷畾涔夐€氱煡閭欢涓婚涓?HTML 鍐呭';
COMMENT ON COLUMN email_templates.id IS '涓婚敭';
COMMENT ON COLUMN email_templates.event IS '浜嬩欢鐮?password_reset=瀵嗙爜閲嶇疆 / verify_email=閭楠岃瘉 / welcome=娆㈣繋淇?;
COMMENT ON COLUMN email_templates.language IS '璇█鐮?zh=涓枃 / en=鑻辨枃';
COMMENT ON COLUMN email_templates.subject IS '涓婚妯℃澘,鏀寔 {{site_name}} 绛夊彉閲?;
COMMENT ON COLUMN email_templates.html IS 'HTML 妯℃澘,鏀寔 {{site_name}}/{{reset_link}}/{{code}} 绛夊彉閲?;
COMMENT ON COLUMN email_templates.created_by IS '鍒涘缓浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN email_templates.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN email_templates.updated_by IS '淇敼浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN email_templates.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN email_templates.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN email_templates.deleted_by IS '鍒犻櫎浜?users.id;0 琛ㄧず绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN email_templates.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

COMMENT ON TABLE email_verify_codes IS '娉ㄥ唽閭楠岃瘉鐮?鐭懡涓€娆℃€ц褰?闃叉満鍣ㄤ汉鎵归噺娉ㄥ唽';
COMMENT ON COLUMN email_verify_codes.id IS '涓婚敭';
COMMENT ON COLUMN email_verify_codes.email IS '鎺ユ敹楠岃瘉鐮佺殑閭鍦板潃(灏忓啓)';
COMMENT ON COLUMN email_verify_codes.code_hash IS 'SHA-256(楠岃瘉鐮?,涓嶅瓨鏄庢枃';
COMMENT ON COLUMN email_verify_codes.purpose IS '鐢ㄩ€?register=娉ㄥ唽楠岃瘉';
COMMENT ON COLUMN email_verify_codes.expires_at IS '杩囨湡鏃堕棿';
COMMENT ON COLUMN email_verify_codes.used_at IS '浣跨敤鏃堕棿(涓€娆℃€?浣跨敤鍚庡啓鍏?';
COMMENT ON COLUMN email_verify_codes.created_by IS '鍒涘缓浜?0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN email_verify_codes.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN email_verify_codes.updated_by IS '淇敼浜?0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN email_verify_codes.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN email_verify_codes.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN email_verify_codes.deleted_by IS '鍒犻櫎浜?0 琛ㄧず绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN email_verify_codes.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 045_mail_tracking.sql
-- -------------------------
-- 045_mail_tracking.sql:閭欢杩借釜(鍐欎俊椤甸潰鏀圭増:鍙戜欢浜哄彲鏌ョ湅瀵规柟鏄惁宸茶)銆?
-- 鍙戜欢浜哄紑鍚拷韪悗,姣忓皝閭欢涓烘瘡涓敹浠朵汉鐢熸垚闅忔満浠ょ墝,姝ｆ枃 HTML 灏鹃儴宓屽叆 1px 杩借釜鍍忕礌,
-- 鏀朵欢浜哄姞杞芥鏂囨椂缁忓叕寮€绔偣 /api/v1/track/{token} 骞傜瓑鏍囪宸茶(浠?Message-ID 鍏宠仈閭欢)銆?

CREATE TABLE mail_tracking (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT       NOT NULL REFERENCES users(id),
    message_id  TEXT         NOT NULL,
    recipient   TEXT         NOT NULL,
    token       TEXT         NOT NULL,
    is_read     BOOLEAN      NOT NULL DEFAULT FALSE,
    read_at     TIMESTAMPTZ,
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by  BIGINT       NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT       NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- 浠ょ墝鍞竴(鍏紑 URL 涓嶅彲鏋氫妇,闅忔満鐢熸垚)
CREATE UNIQUE INDEX idx_mail_tracking_token ON mail_tracking (token);
-- 鍚屼竴鍙戜欢浜哄悓灏侀偖浠跺悓鏀朵欢浜轰粎涓€鏉¤拷韪褰?杞垹鍚庡彲閲嶅缓)
CREATE UNIQUE INDEX idx_mail_tracking_mail ON mail_tracking (user_id, message_id, recipient) WHERE NOT is_deleted;

-- 濮嬬粓璇锋眰宸茶鍥炴墽(鍐欎俊銆屾洿澶氥€嶈彍鍗?鍕鹃€夊悗榛樿鎵€鏈夐偖浠舵惡甯﹀洖鎵ц姹?
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS always_receipt BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON TABLE mail_tracking IS '閭欢杩借釜璁板綍(鍙戜欢浜哄紑鍚拷韪悗鎸夋敹浠朵汉璁板綍宸茶鐘舵€?';
COMMENT ON COLUMN mail_tracking.user_id IS '鍙戜欢浜?users.id)';
COMMENT ON COLUMN mail_tracking.message_id IS '琚拷韪偖浠剁殑 Message-ID(涓?mail_messages.message_id 瀵瑰簲)';
COMMENT ON COLUMN mail_tracking.recipient IS '鏀朵欢浜哄湴鍧€';
COMMENT ON COLUMN mail_tracking.token IS '杩借釜鍍忕礌浠ょ墝(闅忔満鐢熸垚,鍏紑 URL 涓嶅彲鏋氫妇)';
COMMENT ON COLUMN mail_tracking.is_read IS '鏀朵欢浜烘槸鍚﹀凡鍔犺浇姝ｆ枃(鍗冲凡璇?';
COMMENT ON COLUMN mail_tracking.read_at IS '棣栨鍔犺浇(宸茶)鏃堕棿,鏈涓?NULL';
COMMENT ON COLUMN user_prefs.always_receipt IS '鍐欎俊榛樿璇锋眰宸茶鍥炴墽(鍕鹃€夈€屽缁堝凡璇诲洖鎵с€嶅悗涓?TRUE)';

-- -------------------------
-- 046_label_groups.sql
-- -------------------------
-- 046_label_groups.sql:鏍囩鍒嗙粍瀹炰綋鍖?瀵规爣缃戞槗閭澶у笀銆屾爣绛剧鐞嗐€嶄笁鏍忓脊绐?銆?
-- 鍘?mail_labels.label_group 涓鸿嚜鐢辨枃鏈?鏃犳硶鎺掑簭/闅愯棌/閲嶅懡鍚?姝ゅ鍗囩骇涓虹嫭绔嬪疄浣撹〃,
-- 骞剁粰鏍囩鏈韩琛ユ帓搴忎笌鍙鎬?鏀寔鎷栨嫿鎺掑簭涓庛€岀溂鐫涖€嶆樉闅愩€?

-- 1) 鏍囩缁勮〃
CREATE TABLE IF NOT EXISTS label_groups (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    name        TEXT        NOT NULL,
    sort_order  INT         NOT NULL DEFAULT 0,
    is_visible  BOOLEAN     NOT NULL DEFAULT TRUE,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- 鍚岀敤鎴峰悓鍚嶅垎缁勫敮涓€(杞垹鍚庡彲閲嶅缓鍚屽悕)
CREATE UNIQUE INDEX IF NOT EXISTS uq_label_groups_user_name
    ON label_groups (user_id, lower(name)) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_label_groups_user_order
    ON label_groups (user_id, sort_order) WHERE NOT is_deleted;

COMMENT ON TABLE label_groups IS '閭欢鏍囩鍒嗙粍(鏍囩绠＄悊涓爮銆屾爣绛剧粍銆?濡?绫诲瀷/椤圭洰/杩涘害/浼樺厛绾?';
COMMENT ON COLUMN label_groups.id IS '鑷涓婚敭';
COMMENT ON COLUMN label_groups.user_id IS '鎵€灞炵敤鎴?users.id)';
COMMENT ON COLUMN label_groups.name IS '鍒嗙粍鍚?;
COMMENT ON COLUMN label_groups.sort_order IS '灞曠ず椤哄簭(鎷栨嫿鎺掑簭,瓒婂皬瓒婂墠)';
COMMENT ON COLUMN label_groups.is_visible IS '鏄惁鍦ㄤ晶鏍忓睍绀?TRUE=灞曠ず,FALSE=闅愯棌';
COMMENT ON COLUMN label_groups.created_by IS '鍒涘缓浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN label_groups.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN label_groups.updated_by IS '淇敼浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN label_groups.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN label_groups.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN label_groups.deleted_by IS '鍒犻櫎浜?users.id;0 琛ㄧず绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN label_groups.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- 2) mail_labels:鍒嗙粍澶栭敭 + 鎺掑簭 + 鍙鎬?
ALTER TABLE mail_labels ADD COLUMN IF NOT EXISTS group_id   BIGINT  NOT NULL DEFAULT 0;
ALTER TABLE mail_labels ADD COLUMN IF NOT EXISTS sort_order INT     NOT NULL DEFAULT 0;
ALTER TABLE mail_labels ADD COLUMN IF NOT EXISTS is_visible BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN mail_labels.group_id IS '鎵€灞炴爣绛剧粍(label_groups.id;0=鏈垎缁?';
COMMENT ON COLUMN mail_labels.sort_order IS '缁勫唴灞曠ず椤哄簭(鎷栨嫿鎺掑簭,瓒婂皬瓒婂墠)';
COMMENT ON COLUMN mail_labels.is_visible IS '鏄惁鍦ㄤ晶鏍忓睍绀?TRUE=灞曠ず,FALSE=闅愯棌';

CREATE INDEX IF NOT EXISTS idx_mail_labels_group
    ON mail_labels (user_id, group_id, sort_order) WHERE NOT is_deleted;

-- 3) 瀛橀噺鏁版嵁杩佺Щ:鎶婃棫鐨勮嚜鐢辨枃鏈垎缁勫悕杞垚 label_groups 璁板綍骞跺洖濉?group_id
INSERT INTO label_groups (user_id, name, sort_order, created_by, updated_by)
SELECT DISTINCT l.user_id, l.label_group, 0, 0, 0
FROM mail_labels l
WHERE NOT l.is_deleted AND l.label_group <> ''
ON CONFLICT DO NOTHING;

UPDATE mail_labels l
SET group_id = g.id
FROM label_groups g
WHERE g.user_id = l.user_id AND lower(g.name) = lower(l.label_group)
  AND NOT l.is_deleted AND NOT g.is_deleted AND l.label_group <> '' AND l.group_id = 0;

-- -------------------------
-- 047_cloud_files_ext.sql
-- -------------------------
-- 047_cloud_files_ext.sql:浜戞枃浠跺寮?瀵规爣缃戞槗浠樿垂椤广€岃秴澶ч檮浠惰繃鏈熷彇鍥炪€嶃€屽ぇ甯堜簯绌洪棿銆?鏈」鐩厤璐?銆?
-- expires_at 鍒版湡鍚庨摼鎺ュけ鏁?浣嗘枃浠跺湪 retain_until 涔嬪墠浠嶄繚鐣欏湪鏈嶅姟鍣?鍙敱鎵€鏈夎€呯画鏈熷彇鍥?
-- is_permanent 涓洪暱鏈熶繚鐣欐爣璁?姘镐笉鍙備笌杩囨湡娓呯悊銆?

ALTER TABLE cloud_files ADD COLUMN IF NOT EXISTS retain_until  TIMESTAMPTZ;
ALTER TABLE cloud_files ADD COLUMN IF NOT EXISTS is_permanent  BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN cloud_files.retain_until IS '鏈嶅姟鍣ㄤ繚鐣欐埅姝㈡椂闂?閾炬帴杩囨湡鍚庣殑鍙彇鍥炴湡闄?NULL 瑙嗕负涓?expires_at 鐩稿悓)';
COMMENT ON COLUMN cloud_files.is_permanent IS '闀挎湡淇濈暀:TRUE=涓嶅弬涓庤繃鏈熸竻鐞?FALSE=鎸?retain_until 娓呯悊';

-- 瀛橀噺鏁版嵁:淇濈暀鏈?= 鍘熸湁鏁堟湡 + 30 澶╁彇鍥炲闄?
UPDATE cloud_files SET retain_until = expires_at + INTERVAL '30 days'
WHERE retain_until IS NULL;

-- 娓呯悊浠诲姟鏀规寜 retain_until 鎵弿
DROP INDEX IF EXISTS idx_cloud_files_expire;
CREATE INDEX IF NOT EXISTS idx_cloud_files_retain
    ON cloud_files (retain_until) WHERE NOT is_deleted AND NOT is_permanent;
CREATE INDEX IF NOT EXISTS idx_cloud_files_user
    ON cloud_files (user_id, created_at DESC) WHERE NOT is_deleted;

-- -------------------------
-- 048_tasks_contacts_ext.sql
-- -------------------------
-- 048_tasks_contacts_ext.sql:寰呭姙涓庨€氳褰曞瓧娈佃ˉ鍏?瀵规爣缃戞槗銆屽緟鍔炪€嶆彁閱?浼樺厛绾т笌閫氳褰曞父鐢ㄨ仈绯讳汉)銆?

-- 1) tasks:鎻愰啋鏃堕棿銆佷紭鍏堢骇銆佸娉ㄦ弿杩?
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS remind_at   TIMESTAMPTZ;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS remind_sent BOOLEAN  NOT NULL DEFAULT FALSE;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS priority    SMALLINT NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS description TEXT     NOT NULL DEFAULT '';

COMMENT ON COLUMN tasks.remind_at IS '鎻愰啋鏃堕棿(NULL=涓嶆彁閱?鍒扮偣缁忎簨浠舵€荤嚎鎺ㄩ€佸墠绔?';
COMMENT ON COLUMN tasks.remind_sent IS '鎻愰啋鏄惁宸叉帹閫?闃查噸澶嶆帹閫?';
COMMENT ON COLUMN tasks.priority IS '浼樺厛绾?0=鏅€?1=閲嶈,2=绱ф€?;
COMMENT ON COLUMN tasks.description IS '浠诲姟澶囨敞鎻忚堪';

-- 鎻愰啋鎵弿绱㈠紩:浠呮湭瀹屾垚銆佹湭鎺ㄩ€併€佹湁鎻愰啋鏃堕棿鐨勪换鍔?
CREATE INDEX IF NOT EXISTS idx_tasks_remind ON tasks (remind_at)
    WHERE NOT is_deleted AND NOT done AND NOT remind_sent AND remind_at IS NOT NULL;

-- 2) contacts:鏄熸爣(甯哥敤鑱旂郴浜?
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS starred BOOLEAN NOT NULL DEFAULT FALSE;
COMMENT ON COLUMN contacts.starred IS '鏄熸爣鑱旂郴浜?甯哥敤鑱旂郴浜虹疆椤跺睍绀?';

CREATE INDEX IF NOT EXISTS idx_contacts_starred ON contacts (user_id) WHERE NOT is_deleted AND starred;

-- -------------------------
-- 049_mail_recovery.sql
-- -------------------------
-- 049_mail_recovery.sql:閭欢璇垹鎭㈠(瀵规爣缃戞槗浠樿垂椤广€岄偖浠惰鍒犳仮澶嶃€?鏈」鐩厤璐?銆?
-- 鍨冨溇绠便€屽交搴曞垹闄ゃ€嶄笉鍐嶇珛鍗崇墿鐞嗗垹闄?閭欢鏂囦欢绉诲叆鐢ㄦ埛 Maildir 鐨?Recovery 鐩綍,
-- 绱㈠紩琛岃蒋鍒犲苟璁板綍 purged_at;鍦?limits.mail_recovery_days 澶╁唴鍙竴閿仮澶?杩囨湡鍚庣敱鍚庡彴浠诲姟鐗╃悊娓呴櫎銆?

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS purged_at TIMESTAMPTZ;

COMMENT ON COLUMN mail_messages.purged_at IS '杩涘叆鍙仮澶嶅尯鐨勬椂闂?褰诲簳鍒犻櫎鏃跺啓鍏?NULL=闈炶鍒犳仮澶嶆潵婧?涓嶅彲鎭㈠)';

-- 鍙仮澶嶅垪琛ㄤ笌鍒版湡娓呯悊閮芥寜 purged_at 鎵弿
CREATE INDEX IF NOT EXISTS idx_mail_messages_purged
    ON mail_messages (user_id, purged_at DESC) WHERE is_deleted AND purged_at IS NOT NULL;

-- -------------------------
-- 050_appearance_custom.sql
-- -------------------------
-- 050_appearance_custom.sql:鑷畾涔夌毊鑲?瀵规爣缃戞槗浠樿垂椤广€屼釜鎬х毊鑲ゃ€?鏈」鐩厤璐?銆?
-- 鐢ㄦ埛鍦ㄩ璁鹃厤鑹蹭箣澶栧彲鑷畾涔変富鑹蹭笌鑳屾櫙鑹?鍓嶇瀛?hex 鍊?閫変腑 accent="custom" 鏃剁敓鏁堛€?
-- 绌哄€艰〃绀烘湭璁剧疆(鍥為€€鍒伴粯璁?snow 閰嶈壊)銆?

ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS appearance_custom_accent TEXT;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS appearance_custom_bg TEXT;

COMMENT ON COLUMN user_prefs.appearance_custom_accent IS '鑷畾涔変富鑹?hex(濡?#4f46e5);accent=custom 鏃剁敓鏁?绌?鏈缃?;
COMMENT ON COLUMN user_prefs.appearance_custom_bg IS '鑷畾涔夎儗鏅壊 hex(濡?#1a1a2e);accent=custom 鏃剁敓鏁?绌?鏈缃?;

-- -------------------------
-- 051_alias_requests.sql
-- -------------------------
-- 051_alias_requests.sql:闈撳彿鍒悕鐢宠(瀵规爣缃戞槗浠樿垂椤广€孷IP 灏婅吹閭銆?鏈」鐩厤璐?銆?
-- 鐢ㄦ埛鍙湪璁剧疆涓績鐢宠鐭湴鍧€鍒悕(3鈥? 浣?local part),绠＄悊绔鎵规垨鐩存帴鎸夎鍒欐斁琛屻€?
-- 瀹℃壒閫氳繃鍚庣郴缁熻嚜鍔ㄥ垱寤?aliases 璁板綍,灏嗗埆鍚嶆寚鍚戠敤鎴蜂富閭鍦板潃銆?

CREATE TABLE IF NOT EXISTS alias_requests (
    id          BIGSERIAL    PRIMARY KEY,
    user_id     BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    local_part  TEXT         NOT NULL,
    domain_id   BIGINT       NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    status      TEXT         NOT NULL DEFAULT 'pending', -- pending / approved / rejected
    reason      TEXT         NOT NULL DEFAULT '',  -- 鐢宠鐞嗙敱(鐢ㄦ埛濉啓)
    review_note TEXT         NOT NULL DEFAULT '',  -- 瀹℃壒澶囨敞(绠＄悊鍛樺～鍐?
    -- 鏍囧噯杞垹闄ゅ瓧娈?AGENTS.md 搂3.1)
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by  BIGINT       NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT       NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ  NULL
);

-- 鍚屼竴鐢ㄦ埛瀵瑰悓涓€ local_part 鐨勬湭澶勭悊鐢宠鍞竴(杞垹闄ゅ悗鍙噸鏂扮敵璇?
CREATE UNIQUE INDEX IF NOT EXISTS idx_alias_requests_user_local
    ON alias_requests (user_id, local_part, domain_id) WHERE NOT is_deleted;

-- 鎸夌姸鎬佹煡璇?绠＄悊绔鎵瑰垪琛?
CREATE INDEX IF NOT EXISTS idx_alias_requests_status
    ON alias_requests (status, created_at) WHERE NOT is_deleted;

COMMENT ON TABLE alias_requests IS '闈撳彿鍒悕鐢宠琛?瀵规爣缃戞槗 VIP 閭,鏈」鐩厤璐?;鐢ㄦ埛鐢宠鐭湴鍧€鍒悕,绠＄悊绔鎵?;
COMMENT ON COLUMN alias_requests.id IS '鑷涓婚敭';
COMMENT ON COLUMN alias_requests.user_id IS '鐢宠鐢ㄦ埛 ID(users.id)';
COMMENT ON COLUMN alias_requests.local_part IS '鐢宠鐨勫埆鍚?local part(3鈥? 浣嶇煭鍦板潃)';
COMMENT ON COLUMN alias_requests.domain_id IS '鐢宠鐨勫煙 ID(domains.id)';
COMMENT ON COLUMN alias_requests.status IS '瀹℃壒鐘舵€?pending(寰呭)/approved(閫氳繃)/rejected(椹冲洖)';
COMMENT ON COLUMN alias_requests.reason IS '鐢宠鐞嗙敱(鐢ㄦ埛濉啓)';
COMMENT ON COLUMN alias_requests.review_note IS '瀹℃壒澶囨敞(绠＄悊鍛樺～鍐?';
COMMENT ON COLUMN alias_requests.created_by IS '鍒涘缓浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN alias_requests.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN alias_requests.updated_by IS '淇敼浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN alias_requests.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN alias_requests.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN alias_requests.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺/鏈垹闄?';
COMMENT ON COLUMN alias_requests.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 052_security_guard.sql
-- -------------------------
-- 052_security_guard.sql:瀹夊叏绠″(瀵规爣缃戞槗浠樿垂椤广€屽畨鍏ㄧ瀹躲€?鏈」鐩厤璐?銆?
-- 鍘绘帀鐭俊涓?AI 绫诲姛鑳?淇濈暀鍦扮悊鍥存爮銆丮FA 绛栫暐銆佹晱鎰熼偖浠跺姞閿佽鍒欍€佸畨鍏ㄦ祻瑙堛€?
-- 鍦扮悊鍥存爮鐢?IP CIDR 娈?JSON 瀛樺偍(涓嶅紩鍏ュ閮?IP 鍦扮悊浣嶇疆 API)銆?

-- 鐢ㄦ埛鍋忓ソ澧炲姞瀹夊叏绠″瀛楁
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS login_geo_fence TEXT;        -- 鍦扮悊鍥存爮:鍏佽鐨?IP CIDR 娈?JSON 鏁扮粍(绌?涓嶉檺)
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS mfa_policy TEXT NOT NULL DEFAULT 'off'; -- MFA 绛栫暐:off/new_device/always
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS mfa_trust_days INT NOT NULL DEFAULT 30;  -- 淇′换璁惧澶╂暟(new_device 绛栫暐鐢?

COMMENT ON COLUMN user_prefs.login_geo_fence IS '鍦扮悊鍥存爮:鍏佽鐨?IP CIDR 娈?JSON 鏁扮粍(濡?["192.168.0.0/16"]);绌?涓嶉檺';
COMMENT ON COLUMN user_prefs.mfa_policy IS 'MFA 绛栫暐:off(榛樿)/new_device(鏂拌澶囪姹?2FA)/always(姣忔瑕佹眰 2FA)';
COMMENT ON COLUMN user_prefs.mfa_trust_days IS '淇′换璁惧澶╂暟(new_device 绛栫暐:璇ュぉ鏁板唴鍚?IP 涓嶅啀瑕佹眰 2FA)';

-- 鏁忔劅閭欢鍔犻攣瑙勫垯琛?
CREATE TABLE IF NOT EXISTS mail_lock_rules (
    id          BIGSERIAL    PRIMARY KEY,
    user_id     BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    match_type  TEXT         NOT NULL,         -- sender(鍙戜欢浜哄湴鍧€)/subject(涓婚鍏抽敭璇?/label(鏍囩 ID)
    match_value TEXT         NOT NULL,         -- 鍖归厤鍊?
    -- 鏍囧噯杞垹闄ゅ瓧娈?AGENTS.md 搂3.1)
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_by  BIGINT       NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT       NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ  NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_mail_lock_rules_user_type_value
    ON mail_lock_rules (user_id, match_type, match_value) WHERE NOT is_deleted;

CREATE INDEX IF NOT EXISTS idx_mail_lock_rules_user
    ON mail_lock_rules (user_id) WHERE NOT is_deleted;

COMMENT ON TABLE mail_lock_rules IS '鏁忔劅閭欢鍔犻攣瑙勫垯(瀹夊叏绠″):鍛戒腑瑙勫垯鐨勯偖浠跺湪闃呰鍓嶈姹傚簲鐢ㄥ畨鍏ㄩ攣浜屾楠岃瘉';
COMMENT ON COLUMN mail_lock_rules.id IS '鑷涓婚敭';
COMMENT ON COLUMN mail_lock_rules.user_id IS '鎵€灞炵敤鎴?ID(users.id)';
COMMENT ON COLUMN mail_lock_rules.match_type IS '鍖归厤绫诲瀷:sender(鍙戜欢浜哄湴鍧€)/subject(涓婚鍏抽敭璇?/label(鏍囩 ID)';
COMMENT ON COLUMN mail_lock_rules.match_value IS '鍖归厤鍊?鍙戜欢浜哄湴鍧€/涓婚鍏抽敭璇?鏍囩 ID)';
COMMENT ON COLUMN mail_lock_rules.created_by IS '鍒涘缓浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN mail_lock_rules.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_lock_rules.updated_by IS '淇敼浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN mail_lock_rules.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_lock_rules.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN mail_lock_rules.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺/鏈垹闄?';
COMMENT ON COLUMN mail_lock_rules.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 053_user_whitelist.sql
-- -------------------------
-- 053_user_whitelist.sql:鐢ㄦ埛绾ф敹淇＄櫧鍚嶅崟(闃舵鍥涖€岄粦鐧藉悕鍗曞湪鎶曢€掑墠鐢熸晥銆嶈ˉ鍏?銆?
-- 鍛戒腑鐧藉悕鍗曠殑鍙戜欢浜?绮剧‘鍦板潃鎴?@鍩熷悕)鍦?SMTP 鎶曢€掓椂璺宠繃鍙嶅瀮鍦句笌榛戝悕鍗曞垽瀹?鐩存帴杩涙敹浠剁銆?
-- 涓?blacklist 鍚岃鍒欏尮閰?瀹屾暣鍦板潃鎴?@鍩熷悕(鍚瓙鍩?鐐硅竟鐣?銆?

ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS whitelist TEXT;

COMMENT ON COLUMN user_prefs.whitelist IS '鏀朵俊鐧藉悕鍗?JSON 鏁扮粍(濡?["alice@example.com","@trusted.com"];绌?涓嶉檺);鍛戒腑鑰呰烦杩囧弽鍨冨溇/榛戝悕鍗曠洿鎺ヨ繘鏀朵欢绠?;

-- -------------------------
-- 054_user_prefs_null_fix.sql
-- -------------------------
-- 054_user_prefs_null_fix.sql:瀛橀噺 user_prefs 琛?NULL 褰掍竴(GetUserPrefs 鎵弿 string 闇€瑕侀潪 NULL)銆?
-- 鑳屾櫙:050/052/053 杩佺Щ浠ユ棤 DEFAULT 鐨?ADD COLUMN 鏂板 TEXT 鍒?杩佺Щ鍓嶅凡瀛樺湪鐨?
-- 鐢ㄦ埛鍋忓ソ琛屽湪杩欎簺鍒椾笂涓?NULL,瀵艰嚧 SELECT 鎵弿 *string 鎶ラ敊(can't scan NULL into *string),
-- /prefs 鎺ュ彛 500,璁剧疆涓績鍏ㄩ摼璺鍋忓ソ澶辫触銆傛澶勪竴娆℃€у綊涓€涓虹┖涓?
-- 姝ゅ悗 UpsertUserPrefs 鎬绘槸鍐欏叆鍏ㄥ垪(绌轰覆),涓嶄細鍐嶄骇鐢?NULL銆?

UPDATE user_prefs
SET appearance_custom_accent = COALESCE(appearance_custom_accent, ''),
    appearance_custom_bg = COALESCE(appearance_custom_bg, ''),
    login_geo_fence = COALESCE(login_geo_fence, ''),
    whitelist = COALESCE(whitelist, ''),
    updated_at = now()
WHERE appearance_custom_accent IS NULL OR appearance_custom_bg IS NULL
   OR login_geo_fence IS NULL OR whitelist IS NULL;

-- -------------------------
-- 055_reg_trusted_email_approval.sql
-- -------------------------
-- 055_reg_trusted_email_approval.sql:娉ㄥ唽淇′换閭涓庢敞鍐屽鏍?
-- 淇娉ㄥ唽鏃堕獙璇佺爜鍙戝埌灏氭湭鍒涘缓鐨勬湰鍩熼偖绠辩殑姝诲惊鐜己闄?
--   1. 鏂板 trusted_email 鍒?娉ㄥ唽鏃跺～鍐欑殑鍙揪澶栭儴閭,鐢ㄤ簬鎺ユ敹娉ㄥ唽楠岃瘉鐮?
--   2. 鏂板 status 鍒?鍖哄垎寰呭鏍?pending_review)涓庢甯?active)璐﹀彿銆?

ALTER TABLE users ADD COLUMN IF NOT EXISTS trusted_email TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS status      TEXT NOT NULL DEFAULT 'active';

COMMENT ON COLUMN users.trusted_email IS '娉ㄥ唽鏃跺～鍐欑殑淇′换閭(鐢ㄤ簬鎺ユ敹娉ㄥ唽楠岃瘉鐮?楠岃瘉閭鍙揪鎬?';
COMMENT ON COLUMN users.status IS '璐﹀彿鐘舵€?active(姝ｅ父,鍚鐞嗗憳绂佺敤鐨?/pending_review(寰呭鏍?';

-- 寰呭鏍哥敤鎴风储寮?绠＄悊绔鏍稿垪琛ㄦ煡璇?
CREATE INDEX IF NOT EXISTS idx_users_status_pending
    ON users(status, created_at)
    WHERE status = 'pending_review' AND NOT is_deleted;

-- -------------------------
-- 056_outbox_message_id.sql
-- -------------------------
-- 056_outbox_message_id.sql:outbox 琛ㄦ柊澧?message_id 鍒?鍏宠仈 mail_messages.message_id 鐢?銆?
-- 鍏ラ槦鏃朵粠閭欢澶磋В鏋?Message-ID 鍐欏叆,渚涢偖浠跺鏌ュ垪琛?LEFT JOIN 鍏宠仈鍙戦€佺姸鎬併€?

ALTER TABLE outbox ADD COLUMN IF NOT EXISTS message_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_outbox_message_id ON outbox(message_id) WHERE message_id != '';

COMMENT ON COLUMN outbox.message_id IS '鍘熷閭欢 Message-ID 澶?鍏宠仈 mail_messages.message_id 鐢?鍏ラ槦鏃朵粠閭欢澶磋В鏋?';

-- -------------------------
-- 057_user_limits.sql
-- -------------------------
-- 璐︽埛绾ч搴?15 涓彲绌哄垪杩藉姞鍒?users 琛ㄣ€?
-- 璇箟:NULL=璺熼殢绯荤粺榛樿(config.yaml)銆?=涓嶉檺銆?0=鍏蜂綋鍊笺€?
-- Go 渚х敤鎸囬拡鎵弿,鍙┖鍒楀畨鍏ㄣ€?

ALTER TABLE users ADD COLUMN IF NOT EXISTS max_mails              INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS cloud_max_file_bytes   BIGINT  NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_group_recipients   INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS cloud_retain_days      INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS cloud_quota_bytes      BIGINT  NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS cloud_ttl_days         INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_filter_rules       INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_aggregate_rules    INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_contact_groups     INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_mail_templates     INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_devices            INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_external_accounts  INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_notes              INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mail_recovery_days     INT     NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS trash_retention_days   INT     NULL;

COMMENT ON COLUMN users.max_mails             IS '閭欢灏佹暟涓婇檺(NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.cloud_max_file_bytes  IS '浜戞枃浠跺崟鏂囦欢涓婇檺瀛楄妭(NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.max_group_recipients  IS '缇ゅ彂鏀朵欢浜轰笂闄?NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.cloud_retain_days     IS '浜戞枃浠跺け鏁堥摼鎺ヤ繚鐣欏ぉ鏁?NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.cloud_quota_bytes     IS '浜戠┖闂存€婚厤棰濆瓧鑺?NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.cloud_ttl_days        IS '浜戞枃浠跺垎浜摼鎺ユ湁鏁堝ぉ鏁?NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.max_filter_rules      IS '鏉ヤ俊鍒嗙被瑙勫垯鏉℃暟涓婇檺(NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.max_aggregate_rules   IS '閭欢鑱氬悎瑙勫垯鏉℃暟涓婇檺(NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.max_contact_groups    IS '鑱旂郴浜虹兢缁?閭欢缇?涓暟涓婇檺(NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.max_mail_templates    IS '閭欢妯℃澘涓暟涓婇檺(NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.max_devices           IS '骞跺彂鐧诲綍璁惧鏁颁笂闄?NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.max_external_accounts IS '鍏宠仈澶栭儴閭鏁颁笂闄?NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.max_notes             IS '閭欢澶囨敞(绗旇)绡囨暟涓婇檺(NULL=绯荤粺榛樿,0=涓嶉檺)';
COMMENT ON COLUMN users.mail_recovery_days    IS '璇垹鎭㈠鍖轰繚鐣欏ぉ鏁?NULL=绯荤粺榛樿,0=涓嶄繚鐣?';
COMMENT ON COLUMN users.trash_retention_days  IS '鍨冨溇绠变繚瀛樺ぉ鏁?NULL=绯荤粺榛樿,0=涓嶉檺,鐢ㄦ埛鑷 trash_auto_purge_days 浼樺厛)';

-- 閭欢鑱氬悎瑙勫垯琛?璐︽埛绾?鐢ㄦ埛鑷鎸夎鍒欏綊缁勯偖浠?
CREATE TABLE IF NOT EXISTS mail_aggregate_rules (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT        NOT NULL DEFAULT '',
    field       TEXT        NOT NULL DEFAULT 'from',   -- from / subject / to
    pattern     TEXT        NOT NULL DEFAULT '',        -- 鍖归厤瀛愪覆(澶у皬鍐欎笉鏁忔劅)
    active      BOOLEAN     NOT NULL DEFAULT TRUE,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_aggregate_rules_user ON mail_aggregate_rules(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE mail_aggregate_rules IS '閭欢鑱氬悎瑙勫垯(鐢ㄦ埛鎸夊瓧娈?瀛愪覆褰掔粍閭欢涓鸿櫄鎷熶細璇?';
COMMENT ON COLUMN mail_aggregate_rules.user_id IS '鎵€灞炵敤鎴?users.id)';
COMMENT ON COLUMN mail_aggregate_rules.name IS '瑙勫垯鍚嶇О(鐢ㄦ埛鍙)';
COMMENT ON COLUMN mail_aggregate_rules.field IS '鍖归厤瀛楁(from/subject/to)';
COMMENT ON COLUMN mail_aggregate_rules.pattern IS '鍖归厤瀛愪覆(澶у皬鍐欎笉鏁忔劅)';
COMMENT ON COLUMN mail_aggregate_rules.active IS '鏄惁鍚敤';

-- -------------------------
-- 058_aggregate_rules_enhance.sql
-- -------------------------
-- 鑱氬悎瑙勫垯澧炲己锛氭敮鎸佹帓搴忋€佺郴缁熺敓鎴愭爣璇嗐€佹寜璐﹀彿褰掑睘銆?
-- 瑙勫垯鐢辩郴缁熸牴鎹巻鍙查偖浠跺彂浠朵汉鍦板潃鑷姩姹囨€荤敓鎴愶紝鐢ㄦ埛鍙兘鎺掑簭鍜屽垹闄ゃ€?

ALTER TABLE mail_aggregate_rules
    ADD COLUMN IF NOT EXISTS sort_order INT     NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS is_system  BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS account_id BIGINT  NOT NULL DEFAULT 0;

COMMENT ON COLUMN mail_aggregate_rules.sort_order IS '鍚岃处鍙峰唴瑙勫垯鎵ц椤哄簭(灏忓湪鍓?';
COMMENT ON COLUMN mail_aggregate_rules.is_system  IS '鏄惁绯荤粺鏍规嵁鍘嗗彶閭欢鑷姩鐢熸垚(鐢ㄦ埛涓嶅彲鏂板)';
COMMENT ON COLUMN mail_aggregate_rules.account_id IS '瑙勫垯褰掑睘璐﹀彿:0=鏈湴璐﹀彿,>0=澶栭儴浠ｆ敹璐﹀彿(external_accounts.id)';

-- -------------------------
-- 059_mailread_prefs.sql
-- -------------------------
-- 閭欢璇诲啓璁剧疆椤规寔涔呭寲(浼氳瘽鑱氬悎/鍙戜欢浜哄ご鍍?鎺ㄥ箍鑱氬悎/璇诲悗鏍囧凡璇?蹇嵎鏂囦欢澶?
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS thread_aggregate_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS show_sender_avatar       BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS promo_aggregate_enabled  BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS mark_read_after_open     BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS show_quick_folders       BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN user_prefs.thread_aggregate_enabled IS '閭欢鍒楄〃锛氫細璇濊仛鍚?;
COMMENT ON COLUMN user_prefs.show_sender_avatar       IS '閭欢鍒楄〃锛氭樉绀哄彂浠朵汉澶村儚';
COMMENT ON COLUMN user_prefs.promo_aggregate_enabled  IS '閭欢鍒楄〃锛氭帹骞块偖浠惰仛鍚?;
COMMENT ON COLUMN user_prefs.mark_read_after_open     IS '闃呰閭欢鍚庣珛鍗虫爣涓哄凡璇?;
COMMENT ON COLUMN user_prefs.show_quick_folders       IS '鏂囦欢澶瑰垪琛細鏄剧ず蹇嵎鏂囦欢澶?;

-- -------------------------
-- 060_folders_labels_prefs.sql
-- -------------------------
-- 060_folders_labels_prefs.sql:鏂囦欢澶?鏍囩璁剧疆椤靛亸濂芥寔涔呭寲銆?
-- 鏀寔绯荤粺鏂囦欢澶逛笌鑷畾涔夋枃浠跺す鐨勬樉绀?show)/鎶樺彔(collapse)/闅愯棌(hide)鐘舵€?
-- 浠ュ強渚ф爮銆岃秴澶ч檮浠躲€嶅叆鍙ｆ樉闅愩€?

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS folder_visibility TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS show_large_attachments BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN user_prefs.folder_visibility IS '鏂囦欢澶规樉闅?鎶樺彔鐘舵€?JSON(濡?{"inbox":"show","drafts":"collapse","spam":"hide"});绌哄璞¤〃绀哄叏閮ㄩ粯璁ゆ樉绀?;
COMMENT ON COLUMN user_prefs.show_large_attachments IS '鏄惁鏄剧ず銆岃秴澶ч檮浠躲€嶅叆鍙?TRUE=鏄剧ず(榛樿),FALSE=闅愯棌';

-- -------------------------
-- 061_label_account_groups.sql
-- -------------------------
-- 061_label_account_groups.sql:鏍囩缁勪笌鏍囩鎸夐偖绠辫处鍙烽殧绂?瀵规爣缃戞槗閭澶у笀銆屾爣绛剧鐞嗐€?銆?
-- 姣忎釜閭璐﹀彿(鏈湴璐﹀彿 + 姣忎釜澶栭儴浠ｆ敹璐﹀彿)鎷ユ湁鐙珛鐨勬爣绛剧粍涓庢爣绛句綋绯?
-- 瑙ｅ喅銆屾爣绛炬湭鎸夎处鍙峰垎缁勭鐞嗐€嶄互鍙娿€屾湭鍒嗙粍鏃犳硶鍒犻櫎/閲嶅懡鍚嶃€嶇殑闂銆?

-- 1) label_groups 澧炲姞璐﹀彿褰掑睘
ALTER TABLE label_groups
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN label_groups.account_id IS '鎵€灞為偖绠辫处鍙?0=鏈湴璐﹀彿,>0=澶栭儴浠ｆ敹璐﹀彿(external_accounts.id)';

-- 鍘熷敮涓€绱㈠紩鏀逛负鍖呭惈 account_id,鍏佽涓嶅悓璐﹀彿鎷ユ湁鍚屽悕鍒嗙粍
DROP INDEX IF EXISTS uq_label_groups_user_name;
CREATE UNIQUE INDEX IF NOT EXISTS uq_label_groups_user_account_name
    ON label_groups (user_id, account_id, lower(name)) WHERE NOT is_deleted;

DROP INDEX IF EXISTS idx_label_groups_user_order;
CREATE INDEX IF NOT EXISTS idx_label_groups_user_account_order
    ON label_groups (user_id, account_id, sort_order) WHERE NOT is_deleted;

-- 2) mail_labels 澧炲姞璐﹀彿褰掑睘
ALTER TABLE mail_labels
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN mail_labels.account_id IS '鎵€灞為偖绠辫处鍙?0=鏈湴璐﹀彿,>0=澶栭儴浠ｆ敹璐﹀彿(external_accounts.id);鏍囩鍙兘鎵撳湪鍚岃处鍙烽偖浠朵笂';

-- 鍘熷敮涓€绱㈠紩鏀逛负鍖呭惈 account_id,鍏佽涓嶅悓璐﹀彿鎷ユ湁鍚屽悕鏍囩
DROP INDEX IF EXISTS uq_mail_labels_user_name;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_labels_user_account_name
    ON mail_labels (user_id, account_id, lower(name)) WHERE NOT is_deleted;

DROP INDEX IF EXISTS idx_mail_labels_group;
CREATE INDEX IF NOT EXISTS idx_mail_labels_account_group
    ON mail_labels (user_id, account_id, group_id, sort_order) WHERE NOT is_deleted;

-- 3) 涓烘瘡涓凡鏈夎处鍙峰垱寤洪粯璁ゃ€屾湭鍒嗙粍銆嶆爣绛剧粍
-- 鏈湴璐﹀彿(account_id=0) + 璇ョ敤鎴蜂笅鎵€鏈夋湭鍒犻櫎鐨勫閮ㄨ处鍙?
INSERT INTO label_groups (user_id, account_id, name, sort_order, created_by, updated_by)
SELECT DISTINCT u.user_id, u.account_id, '鏈垎缁?, 0, 0, 0
FROM (
    SELECT user_id, 0::BIGINT AS account_id FROM mail_labels WHERE NOT is_deleted
    UNION
    SELECT user_id, 0::BIGINT AS account_id FROM label_groups WHERE NOT is_deleted
    UNION
    SELECT user_id, id AS account_id FROM external_accounts WHERE NOT is_deleted
) u
ON CONFLICT (user_id, account_id, lower(name)) WHERE NOT is_deleted DO NOTHING;

-- 4) 灏?group_id=0 鐨勬爣绛捐縼绉诲埌瀵瑰簲璐﹀彿鐨勩€屾湭鍒嗙粍銆嶇粍
-- 鏍囩鐨?account_id 宸茬粡鐢辨楠?2 鐨?DEFAULT 0 濉厖,澶栭儴璐﹀彿鏍囩闇€瑕佸悗缁墜鍔ㄥ綊灞炴垨鏂板缓鏃舵寚瀹?
UPDATE mail_labels l
SET group_id = g.id
FROM label_groups g
WHERE g.user_id = l.user_id
  AND g.account_id = l.account_id
  AND lower(g.name) = '鏈垎缁?
  AND l.group_id = 0
  AND NOT l.is_deleted
  AND NOT g.is_deleted;

-- -------------------------
-- 062_signature_metadata.sql
-- -------------------------
-- 062_signature_metadata.sql: 绛惧悕棰勮鏍峰紡涓庣粨鏋勫寲淇℃伅鍏冩暟鎹?
-- 涓烘敮鎸佺綉鏄撻偖绠卞ぇ甯堝紡绛惧悕璁剧疆(鏍峰紡閫夋嫨/澶村儚/鑱屼綅鍏徃鐢佃瘽绛?銆?

ALTER TABLE signatures ADD COLUMN IF NOT EXISTS metadata TEXT NOT NULL DEFAULT '{}';

COMMENT ON COLUMN signatures.metadata IS '绛惧悕鍏冩暟鎹?JSON:鏍峰紡(style1/style2/style3/custom)銆佸ご鍍?data URL銆佺粨鏋勫寲淇℃伅(濮撳悕/鑱屼綅/鍏徃/鐢佃瘽/閭/鍦板潃/缃戠珯绛?';

-- -------------------------
-- 063_alias_requests_reviewed_at.sql
-- -------------------------
-- 063_alias_requests_reviewed_at.sql: 闈撳彿鍒悕鐢宠鏂板瀹℃壒鏃堕棿瀛楁銆?
-- 鐢ㄤ簬鍓嶇灞曠ず姣忔潯鐢宠鐨勫鏍告椂闂淬€?

ALTER TABLE alias_requests ADD COLUMN IF NOT EXISTS reviewed_at TIMESTAMPTZ NULL;

COMMENT ON COLUMN alias_requests.reviewed_at IS '瀹℃壒鏃堕棿(approved/rejected 鏃跺啓鍏?pending 涓?NULL)';

-- -------------------------
-- 064_account_level_settings.sql
-- -------------------------
-- 064_account_level_settings.sql: 閭璐﹀彿绾ц缃殧绂?
-- 璁┿€岄偖绠辫缃€嶉〉鐨勫啓淇?鏀朵俊/鍏朵粬椤电鑳藉鎸夊乏渚ч€変腑鐨勬湰鍦拌处鍙锋垨澶栭儴浠ｆ敹璐﹀彿鍒嗗埆鏌ヨ涓庝繚瀛樸€?

-- 1) signatures: 澧炲姞璐﹀彿褰掑睘
ALTER TABLE signatures
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN signatures.account_id IS '鎵€灞為偖绠辫处鍙?0=鏈湴璐﹀彿,>0=澶栭儴浠ｆ敹璐﹀彿(external_accounts.id)';

DROP INDEX IF EXISTS idx_signatures_user;
CREATE INDEX IF NOT EXISTS idx_signatures_user_account
    ON signatures (user_id, account_id) WHERE NOT is_deleted;

-- 2) mail_templates: 澧炲姞璐﹀彿褰掑睘
ALTER TABLE mail_templates
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN mail_templates.account_id IS '鎵€灞為偖绠辫处鍙?0=鏈湴璐﹀彿,>0=澶栭儴浠ｆ敹璐﹀彿(external_accounts.id)';

DROP INDEX IF EXISTS uq_mail_templates_user_name;
CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_templates_user_account_name
    ON mail_templates (user_id, account_id, lower(name)) WHERE NOT is_deleted;

-- 3) mail_filters: 澧炲姞璐﹀彿褰掑睘
ALTER TABLE mail_filters
    ADD COLUMN IF NOT EXISTS account_id BIGINT NOT NULL DEFAULT 0;

COMMENT ON COLUMN mail_filters.account_id IS '鎵€灞為偖绠辫处鍙?0=鏈湴璐﹀彿,>0=澶栭儴浠ｆ敹璐﹀彿(external_accounts.id);瑙勫垯鍙鍚岃处鍙烽偖浠剁敓鏁?;

DROP INDEX IF EXISTS idx_mail_filters_user;
CREATE INDEX IF NOT EXISTS idx_mail_filters_user_account
    ON mail_filters (user_id, account_id) WHERE NOT is_deleted;

-- 4) user_prefs: 澧炲姞璐﹀彿绾?JSON 瀛楁,鎶婂師 scalar 瀛楁鎸夎处鍙烽殧绂?
-- key 瑙勫垯涓庡墠绔竴鑷? "local" 鎴?"ext:{external_accounts.id}"
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS account_delay_send  TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS account_blacklist   TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS account_whitelist   TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS account_auto_reply  TEXT NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS account_forward     TEXT NOT NULL DEFAULT '{}';

COMMENT ON COLUMN user_prefs.account_delay_send IS '鎸夎处鍙峰欢杩熷彂閫佸垎閽熸暟 JSON:{"local":10,"ext:123":0};0=鍏抽棴';
COMMENT ON COLUMN user_prefs.account_blacklist IS '鎸夎处鍙烽粦鍚嶅崟鍦板潃鏁扮粍 JSON:{"local":["a@example.com"]}';
COMMENT ON COLUMN user_prefs.account_whitelist IS '鎸夎处鍙风櫧鍚嶅崟鍦板潃鏁扮粍 JSON:{"local":["a@example.com"]}';
COMMENT ON COLUMN user_prefs.account_auto_reply IS '鎸夎处鍙疯嚜鍔ㄥ洖澶嶈缃?JSON:{"local":{"enabled":true,"subject":"","body":""}}';
COMMENT ON COLUMN user_prefs.account_forward IS '鎸夎处鍙疯嚜鍔ㄨ浆鍙戣缃?JSON:{"local":{"enabled":true,"address":""}}';

-- 5) 鍘嗗彶鏁版嵁杩佺Щ:鎶婄幇鏈?scalar 鍊煎綊鍏ユ湰鍦拌处鍙?account key = "local")
UPDATE user_prefs
SET account_delay_send = jsonb_build_object('local', delay_send_minutes)::text,
    account_blacklist  = jsonb_build_object('local', COALESCE(blacklist, '[]'))::text,
    account_whitelist  = jsonb_build_object('local', COALESCE(whitelist, '[]'))::text,
    account_auto_reply = jsonb_build_object('local', jsonb_build_object(
        'enabled', auto_reply_enabled,
        'subject', auto_reply_subject,
        'body',    auto_reply_body
    ))::text,
    account_forward    = jsonb_build_object('local', jsonb_build_object(
        'enabled', forward_enabled,
        'address', forward_address
    ))::text
WHERE account_delay_send = '{}'
  AND account_blacklist  = '{}'
  AND account_whitelist  = '{}'
  AND account_auto_reply = '{}'
  AND account_forward    = '{}';

-- -------------------------
-- 065_appearance_font_size.sql
-- -------------------------
-- 065_appearance_font_size.sql:澶栬-鐣岄潰瀛椾綋澶у皬鏈嶅姟绔寔涔呭寲(V9 澧炲己)銆?
-- 妗ｄ綅:small/medium/large/xlarge;绌轰覆=璇ョ浠庢湭淇濆瓨杩?鍓嶇浠ュ叾鏈湴璁剧疆缁х画宸ヤ綔銆?

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS appearance_font_size TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN user_prefs.appearance_font_size IS '澶栬:鐣岄潰瀛椾綋澶у皬(small/medium/large/xlarge;绌?鏈繚瀛樿繃)';

-- -------------------------
-- 066_sessions_device_dedup.sql
-- -------------------------
-- 066_sessions_device_dedup.sql:鐧诲綍璁惧鍘婚噸(鍚屼竴 IP+UA 鍙繚鐣欎竴鏉℃椿璺冧細璇?銆?

-- 1) 鎾ら攢閲嶅鐨勬椿璺冧細璇?鍚?user_id + ip + user_agent 鍙繚鐣?last_seen_at 鏈€鏂扮殑涓€鏉?
--    鍏朵綑鏍囪涓哄凡鎾ら攢(淇濈暀璁板綍浣嗕笉鍐嶈涓烘椿璺冭澶?銆?
UPDATE user_sessions SET revoked_at = now(), updated_at = now()
WHERE id IN (
    SELECT s.id
    FROM user_sessions s
    JOIN (
        SELECT user_id, ip, user_agent, MAX(last_seen_at) AS keep_at
        FROM user_sessions
        WHERE revoked_at IS NULL AND NOT is_deleted
        GROUP BY user_id, ip, user_agent
        HAVING COUNT(*) > 1
    ) dup ON s.user_id = dup.user_id AND s.ip = dup.ip AND s.user_agent = dup.user_agent
    WHERE s.revoked_at IS NULL AND NOT is_deleted AND s.last_seen_at < dup.keep_at
);

-- 2) 閮ㄥ垎鍞竴绱㈠紩:鍚屼竴鐢ㄦ埛 + 鍚屼竴璁惧(IP+UA) 鏈€澶氬彧鏈変竴鏉℃椿璺冧細璇濄€?
--    闃叉骞跺彂鐧诲綍鏃跺嚭鐜伴噸澶嶈銆?
CREATE UNIQUE INDEX IF NOT EXISTS uq_sessions_user_device_active
    ON user_sessions (user_id, ip, user_agent)
    WHERE revoked_at IS NULL AND NOT is_deleted;

COMMENT ON INDEX uq_sessions_user_device_active IS '鍚屼竴鐢ㄦ埛鍚屼竴璁惧(IP+UA)鏈€澶氫竴鏉℃椿璺冧細璇?;

-- -------------------------
-- 067_mail_classification_rules.sql
-- -------------------------
-- 067_mail_classification_rules.sql
-- 閭欢鍒嗙被瑙勫垯:璁㈤槄/骞垮憡/鍨冨溇閭欢鍖归厤鍏抽敭璇?绠＄悊鍛樺彲閰嶇疆,鏇夸唬纭紪鐮?

CREATE TABLE IF NOT EXISTS mail_classification_rules (
    id           BIGSERIAL PRIMARY KEY,
    category     TEXT NOT NULL,
    match_field  TEXT NOT NULL,
    keyword      TEXT NOT NULL,
    is_enabled   BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order   INTEGER NOT NULL DEFAULT 0,
    created_by   BIGINT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by   BIGINT NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted   BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by   BIGINT NOT NULL DEFAULT 0,
    deleted_at   TIMESTAMPTZ
);

-- 閮ㄥ垎鍞竴绱㈠紩:鍚屽垎绫?鍚屽尮閰嶅瓧娈?鍚屽叧閿瘝鍦ㄦ湭鍒犻櫎鏃跺敮涓€
CREATE UNIQUE INDEX IF NOT EXISTS uq_classification_rule_active
    ON mail_classification_rules (category, match_field, keyword)
    WHERE NOT is_deleted;

-- 鏌ヨ绱㈠紩:鎸夊垎绫诲姞杞借鍒欐椂浣跨敤
CREATE INDEX IF NOT EXISTS idx_classification_rules_category
    ON mail_classification_rules (category)
    WHERE NOT is_deleted;

-- 琛ㄦ敞閲?
COMMENT ON TABLE mail_classification_rules IS '閭欢鍒嗙被瑙勫垯:绠＄悊鍛橀厤缃闃?骞垮憡/鍨冨溇閭欢鐨勫尮閰嶅叧閿瘝';
COMMENT ON COLUMN mail_classification_rules.id IS '鑷涓婚敭';
COMMENT ON COLUMN mail_classification_rules.category IS '鍒嗙被:subscription(璁㈤槄)/ads(骞垮憡)/spam(鍨冨溇)';
COMMENT ON COLUMN mail_classification_rules.match_field IS '鍖归厤瀛楁:from_address/subject/body/header';
COMMENT ON COLUMN mail_classification_rules.keyword IS 'LIKE 鍖归厤鍏抽敭璇?涓嶅惈 %%)';
COMMENT ON COLUMN mail_classification_rules.is_enabled IS '鏄惁鍚敤';
COMMENT ON COLUMN mail_classification_rules.sort_order IS '鎺掑簭鏉冮噸,鏁板瓧瓒婂皬瓒婇潬鍓?;
COMMENT ON COLUMN mail_classification_rules.created_by IS '鍒涘缓浜?users.id,0=绯荤粺)';
COMMENT ON COLUMN mail_classification_rules.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_classification_rules.updated_by IS '淇敼浜?users.id,0=绯荤粺)';
COMMENT ON COLUMN mail_classification_rules.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_classification_rules.is_deleted IS '鏄惁鍒犻櫎';
COMMENT ON COLUMN mail_classification_rules.deleted_by IS '鍒犻櫎浜?users.id,0=绯荤粺)';
COMMENT ON COLUMN mail_classification_rules.deleted_at IS '鍒犻櫎鏃堕棿';

-- 鎾榛樿鏁版嵁:璁㈤槄閭欢(鍙戜欢浜哄叧閿瘝 9 涓?+ 涓婚鍏抽敭璇?7 涓?
INSERT INTO mail_classification_rules (category, match_field, keyword, sort_order) VALUES
('subscription', 'from_address', 'noreply', 1),
('subscription', 'from_address', 'no-reply', 2),
('subscription', 'from_address', 'newsletter', 3),
('subscription', 'from_address', 'digest', 4),
('subscription', 'from_address', 'notification', 5),
('subscription', 'from_address', 'update', 6),
('subscription', 'from_address', 'info', 7),
('subscription', 'from_address', 'support', 8),
('subscription', 'from_address', 'mailing', 9),
('subscription', 'subject', '璁㈤槄', 10),
('subscription', 'subject', 'newsletter', 11),
('subscription', 'subject', 'digest', 12),
('subscription', 'subject', 'weekly', 13),
('subscription', 'subject', 'monthly', 14),
('subscription', 'subject', 'update', 15),
('subscription', 'subject', '鏇存柊', 16)
ON CONFLICT DO NOTHING;

-- 鎾榛樿鏁版嵁:骞垮憡閭欢(涓婚鍏抽敭璇?20 涓?
INSERT INTO mail_classification_rules (category, match_field, keyword, sort_order) VALUES
('ads', 'subject', '浼樻儬', 1),
('ads', 'subject', '淇冮攢', 2),
('ads', 'subject', '鎵撴姌', 3),
('ads', 'subject', '鎶樻墸', 4),
('ads', 'subject', '闄愭椂', 5),
('ads', 'subject', '绉掓潃', 6),
('ads', 'subject', '浼樻儬鍒?, 7),
('ads', 'subject', '浠ｉ噾鍒?, 8),
('ads', 'subject', '婊″噺', 9),
('ads', 'subject', '鐗逛环', 10),
('ads', 'subject', '绔嬪噺', 11),
('ads', 'subject', '鍏嶈垂', 12),
('ads', 'subject', '鎶藉', 13),
('ads', 'subject', '绾㈠寘', 14),
('ads', 'subject', 'coupon', 15),
('ads', 'subject', 'sale', 16),
('ads', 'subject', 'promo', 17),
('ads', 'subject', 'discount', 18),
('ads', 'subject', 'offer', 19),
('ads', 'subject', 'deal', 20)
ON CONFLICT DO NOTHING;

-- -------------------------
-- 068_announcements.sql
-- -------------------------
-- 068_announcements.sql:閫氱煡鍏憡(绠＄悊鍛樺悜鍏ㄤ綋鎴栨寚瀹氱敤鎴峰彂甯冪郴缁熷叕鍛?銆?
-- 绠＄悊绔淮鎶ゅ叕鍛婃爣棰樸€佸唴瀹广€佺被鍨嬨€佺疆椤躲€佸彲瑙佽寖鍥?鍏ㄥ憳/鎸囧畾鐢ㄦ埛)銆佹湁鏁堟湡涓庡惎鐢ㄧ姸鎬?
-- 瀹㈡埛绔搩閾涗笅鎷夊睍绀哄綋鍓嶇敤鎴峰彲瑙佺殑鏈鍏憡,鐐瑰嚮鏍囪宸茶銆傚凡璇昏褰曞湪 announcement_reads銆?

CREATE TABLE IF NOT EXISTS announcements (
    id              BIGSERIAL PRIMARY KEY,
    title           TEXT NOT NULL,                       -- 鍏憡鏍囬
    content         TEXT NOT NULL DEFAULT '',           -- 鍏憡鍐呭(绾枃鏈?瀹㈡埛绔浆涔夊悗鍒嗘娓叉煋)
    type            TEXT NOT NULL DEFAULT 'notice',     -- 绫诲瀷:notice(閫氱煡)/ announcement(鍏憡)/ maintenance(缁存姢)
    is_pinned       BOOLEAN NOT NULL DEFAULT FALSE,     -- 鏄惁缃《(瀹㈡埛绔帓搴忔椂缃墠)
    scope           TEXT NOT NULL DEFAULT 'all',        -- 鍙鑼冨洿:all(鍏ㄥ憳)/ specific(鎸囧畾鐢ㄦ埛)
    target_user_ids BIGINT[] NOT NULL DEFAULT '{}',     -- scope=specific 鏃剁殑鐩爣鐢ㄦ埛ID鏁扮粍;scope=all 鏃朵负绌?
    publish_at      TIMESTAMPTZ NULL,                   -- 鐢熸晥鏃堕棿(NULL=绔嬪嵆鐢熸晥;瀹㈡埛绔煡璇?publish_at IS NULL OR <= now())
    expire_at       TIMESTAMPTZ NULL,                    -- 杩囨湡鏃堕棿(NULL=姘镐笉杩囨湡;瀹㈡埛绔煡璇?expire_at IS NULL OR > now())
    is_enabled      BOOLEAN NOT NULL DEFAULT TRUE,       -- 鏄惁鍚敤(FALSE=涓嬬嚎,瀹㈡埛绔笉灞曠ず)
    created_by      BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted      BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by      BIGINT NOT NULL DEFAULT 0,
    deleted_at      TIMESTAMPTZ
);

-- 瀹㈡埛绔彲瑙佹€ф煡璇㈢储寮?鍚敤+鏈蒋鍒?鎸夌疆椤朵笌鍒涘缓鏃堕棿鎺掑簭
CREATE INDEX IF NOT EXISTS idx_announcements_visible
    ON announcements(is_enabled, is_pinned, created_at DESC) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS announcement_reads (
    id              BIGSERIAL PRIMARY KEY,
    announcement_id BIGINT NOT NULL,                    -- 鍏憡ID
    user_id         BIGINT NOT NULL,                    -- 宸茶鐢ㄦ埛ID
    read_at         TIMESTAMPTZ NOT NULL DEFAULT now(), -- 宸茶鏃堕棿
    created_by      BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted      BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by      BIGINT NOT NULL DEFAULT 0,
    deleted_at      TIMESTAMPTZ
);

-- 姣忕敤鎴峰姣忔潯鍏憡浠呬竴鏉″凡璇昏褰?骞傜瓑鏍囪宸茶)
CREATE UNIQUE INDEX IF NOT EXISTS uq_ann_reads
    ON announcement_reads(announcement_id, user_id) WHERE NOT is_deleted;

CREATE INDEX IF NOT EXISTS idx_ann_reads_user
    ON announcement_reads(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE announcements IS '閫氱煡鍏憡:绠＄悊鍛樺彂甯冪殑绯荤粺鍏憡,瀹㈡埛绔搩閾涘睍绀烘湭璇?鏀寔绫诲瀷/缃《/鍙鑼冨洿/鏈夋晥鏈?;
COMMENT ON COLUMN announcements.id IS '涓婚敭';
COMMENT ON COLUMN announcements.title IS '鍏憡鏍囬(灞曠ず鐢?鏃犲敮涓€绾︽潫,鍏佽鍚屽悕)';
COMMENT ON COLUMN announcements.content IS '鍏憡鍐呭(绾枃鏈琛?瀹㈡埛绔浆涔夊悗鎸夋钀芥覆鏌?鍚?service_agreements)';
COMMENT ON COLUMN announcements.type IS '绫诲瀷:notice=閫氱煡 / announcement=鍏憡 / maintenance=缁存姢';
COMMENT ON COLUMN announcements.is_pinned IS '鏄惁缃《:TRUE=瀹㈡埛绔帓搴忔椂缃墠';
COMMENT ON COLUMN announcements.scope IS '鍙鑼冨洿:all=鍏ㄤ綋鐢ㄦ埛 / specific=浠?target_user_ids 涓殑鐢ㄦ埛';
COMMENT ON COLUMN announcements.target_user_ids IS '鐩爣鐢ㄦ埛ID鏁扮粍(scope=specific 鏃剁敓鏁?scope=all 鏃朵负绌?';
COMMENT ON COLUMN announcements.publish_at IS '鐢熸晥鏃堕棿(NULL=绔嬪嵆鐢熸晥;瀹㈡埛绔煡璇㈡椂 publish_at IS NULL OR publish_at <= now())';
COMMENT ON COLUMN announcements.expire_at IS '杩囨湡鏃堕棿(NULL=姘镐笉杩囨湡;瀹㈡埛绔煡璇㈡椂 expire_at IS NULL OR expire_at > now())';
COMMENT ON COLUMN announcements.is_enabled IS '鏄惁鍚敤:FALSE=涓嬬嚎,瀹㈡埛绔笉灞曠ず';
COMMENT ON COLUMN announcements.created_by IS '鍒涘缓浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN announcements.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN announcements.updated_by IS '淇敼浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN announcements.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN announcements.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN announcements.deleted_by IS '鍒犻櫎浜?users.id;0 琛ㄧず绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN announcements.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

COMMENT ON TABLE announcement_reads IS '鍏憡宸茶璁板綍:姣忕敤鎴峰姣忔潯鍏憡鐨勫凡璇荤姸鎬?瀹㈡埛绔搩閾涙湭璇昏鏁扮敤';
COMMENT ON COLUMN announcement_reads.id IS '涓婚敭';
COMMENT ON COLUMN announcement_reads.announcement_id IS '鍏憡ID(announcements.id)';
COMMENT ON COLUMN announcement_reads.user_id IS '宸茶鐢ㄦ埛ID(users.id)';
COMMENT ON COLUMN announcement_reads.read_at IS '宸茶鏃堕棿';
COMMENT ON COLUMN announcement_reads.created_by IS '鍒涘缓浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN announcement_reads.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN announcement_reads.updated_by IS '淇敼浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN announcement_reads.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN announcement_reads.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN announcement_reads.deleted_by IS '鍒犻櫎浜?users.id;0 琛ㄧず绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN announcement_reads.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 069_mail_note.sql
-- -------------------------
-- 閭欢绾у娉ㄥ瓧娈?
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS note TEXT;

COMMENT ON COLUMN mail_messages.note IS '閭欢绾у娉?鐢ㄦ埛鑷畾涔?';

-- -------------------------
-- 070_mail_priority.sql
-- -------------------------
-- 070_mail_priority.sql:绱ф€ラ偖浠舵爣璁?鏀朵俊绔В鏋愪紭鍏堢骇澶村悗鍏ュ簱,鍒楄〃/闃呰椤靛睍绀?銆?
-- 鍙戜俊绔凡鍐欏叆 X-Priority/X-MSMail-Priority;姝ゅ琛ラ綈鏀朵俊绔В鏋愪笌灞曠ず閾捐矾銆?

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS priority BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_messages.priority IS '绱ф€ラ偖浠?鍙戜欢鏂规惡甯?X-Priority 鈮? / Importance / X-MSMail-Priority 澶?';

-- -------------------------
-- 071_imap_flags_cc.sql
-- -------------------------
-- IMAP 鍚堣琛ラ綈:閭欢 cc 鍒椼€丄nswered 鏍囧織銆佽闃呮寔涔呭寲
-- 1) mail_messages 澧炲姞 cc_addresses(IMAP SEARCH CC 妫€绱㈢敤)涓?answered(RFC 3501 \Answered 鏍囧織)
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS cc_addresses TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS answered BOOLEAN NOT NULL DEFAULT FALSE;

-- 鍏ㄦ枃鎼滅储鍚戦噺琛ュ厖 cc(涓庢棦鏈?to_tsvector 绱㈠紩淇濇寔涓€鑷?
CREATE OR REPLACE FUNCTION mail_search_update() RETURNS trigger AS $$
BEGIN
    NEW.search_tsv := to_tsvector('simple',
        coalesce(NEW.subject, '') || ' ' ||
        coalesce(NEW.from_address, '') || ' ' ||
        coalesce(NEW.to_addresses, '') || ' ' ||
        coalesce(NEW.cc_addresses, '') || ' ' ||
        coalesce(NEW.body_text, ''));
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_mail_search ON mail_messages;
CREATE TRIGGER trg_mail_search
    BEFORE INSERT OR UPDATE OF subject, from_address, to_addresses, cc_addresses, body_text
    ON mail_messages
    FOR EACH ROW EXECUTE FUNCTION mail_search_update();

-- 2) IMAP 璁㈤槄鎸佷箙鍖?姣忕敤鎴锋瘡鏂囦欢澶逛竴琛?鏍囧噯瀛楁榻愬,鏌ヨ杩囨护 NOT is_deleted)
CREATE TABLE IF NOT EXISTS imap_subscriptions (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder     TEXT   NOT NULL DEFAULT '',           -- 灏忓啓鏁版嵁搴撴枃浠跺す鍚?
    created_by BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by BIGINT NOT NULL DEFAULT 0,
    deleted_at TIMESTAMPTZ NULL,
    UNIQUE (user_id, folder)
);

COMMENT ON TABLE imap_subscriptions IS 'IMAP 瀹㈡埛绔闃呯殑鏂囦欢澶瑰垪琛?RFC 3501 SUBSCRIBE/LSUB 鎸佷箙鍖?';
COMMENT ON COLUMN imap_subscriptions.folder IS '璁㈤槄鐨勬枃浠跺す鍚?灏忓啓,濡?inbox)';
COMMENT ON COLUMN mail_messages.cc_addresses IS '鎶勯€佸湴鍧€鍒楄〃(閫楀彿鍒嗛殧,IMAP SEARCH CC 妫€绱㈢敤)';
COMMENT ON COLUMN mail_messages.answered IS '鏄惁宸插洖澶?RFC 3501 \Answered 鏍囧織)';

-- -------------------------
-- 072_mail_recent_activity.sql
-- -------------------------
-- 072: 閭欢鏈€杩戞椿鍔ㄦ椂闂存埑(銆屾渶鏂版煡鐪嬨€嶇被鍨嬬瓫閫?鏈€杩戞煡鐪?鍥炲/杞彂/缂栬緫/鏀惰棌)
-- 瀵规爣缃戞槗閭澶у笀銆屾渶杩戞煡鐪嬨€嶈彍鍗?recent 铏氭嫙瑙嗗浘鍦ㄨ繎 7 澶╁熀纭€涓?
-- 鍙寜娲诲姩绫诲瀷杩涗竴姝ョ瓫閫?鏌ョ湅/鍥炲/杞彂/缂栬緫/鏀惰棌),鏃堕棿鎴崇敱瀵瑰簲鎿嶄綔鍐欏叆銆?

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS viewed_at TIMESTAMPTZ NULL;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS replied_at TIMESTAMPTZ NULL;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS forwarded_at TIMESTAMPTZ NULL;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS edited_at TIMESTAMPTZ NULL;
ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS starred_at TIMESTAMPTZ NULL;

-- 鏈€杩戞煡鐪?鍥炲/杞彂/缂栬緫/鏀惰棌閮藉湪銆岃繎 7 澶┿€嶇獥鍙ｅ唴杩囨护,鍗曞垪绱㈠紩鎰忎箟鏈夐檺;
-- 鍔犱竴涓?user_id 缁村害鍓嶇紑绱㈠紩,閬垮厤鍏ㄨ〃 user 杩囨护鏃舵壂鎻忚繃澶с€?
CREATE INDEX IF NOT EXISTS idx_mail_recent_viewed
ON mail_messages (user_id, viewed_at DESC) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_recent_replied
ON mail_messages (user_id, replied_at DESC) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_recent_forwarded
ON mail_messages (user_id, forwarded_at DESC) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_recent_edited
ON mail_messages (user_id, edited_at DESC) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_recent_starred
ON mail_messages (user_id, starred_at DESC) WHERE NOT is_deleted;

COMMENT ON COLUMN mail_messages.viewed_at IS '鏈€杩戞煡鐪嬫椂闂?鎵撳紑璇︽儏/鏍囪宸茶鏃跺啓鍏?NULL=浠庢湭鏌ョ湅)';
COMMENT ON COLUMN mail_messages.replied_at IS '鏈€杩戝洖澶嶆椂闂?鍙戦€佸洖澶?IMAP 缃?\Answered 鏃跺啓鍏?NULL=浠庢湭鍥炲)';
COMMENT ON COLUMN mail_messages.forwarded_at IS '鏈€杩戣浆鍙戞椂闂?鍙戦€佽浆鍙戞椂鍐欏叆;NULL=浠庢湭杞彂)';
COMMENT ON COLUMN mail_messages.edited_at IS '鏈€杩戠紪杈戞椂闂?鑽夌淇濆瓨/閲嶆柊缂栬緫鏃跺啓鍏?NULL=浠庢湭缂栬緫)';
COMMENT ON COLUMN mail_messages.starred_at IS '鏈€杩戞敹钘忔椂闂?鎵撶孩鏃楁椂鍐欏叆,鍙栨秷绾㈡棗鏃剁疆 NULL)';

-- -------------------------
-- 073_mail_list_owner_join.sql
-- -------------------------
-- 073_mail_list_owner_join.sql:瀹㈡埛绔€氳褰曘€屽垱寤?鍔犲叆閭欢缇ゃ€?瀵规爣缃戞槗閭澶у笀)銆?
-- 鏅€氱敤鎴峰彲鍦ㄩ€氳褰曞垱寤洪偖浠剁兢(鏈汉鎵€鍦ㄥ煙),鎴愪负缇や富骞惰嚜鍔ㄥ叆缇?
-- 鍏朵粬鐢ㄦ埛(鍙惈澶栭儴閭)鎻愪氦鍔犲叆鐢宠,缇や富瀹℃壒閫氳繃鍚庢垚涓烘垚鍛樸€?
-- mail_lists 澧炲垪 owner_id(缇や富)銆乶ame(缇ゆ樉绀哄悕);鏂板 mail_list_join_requests 鐢宠瀹℃壒琛ㄣ€?

ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS owner_id BIGINT NOT NULL DEFAULT 0,   -- 缇や富(users.id;0=绠＄悊鍛樺垱寤?
    ADD COLUMN IF NOT EXISTS name     TEXT   NOT NULL DEFAULT '';  -- 缇ゆ樉绀哄悕(缂虹渷鍙栧湴鍧€ local part)

-- 鍔犲叆鐢宠琛?鍚屼竴閭欢缁勫悓涓€閭浠呭厑璁镐竴鏉″緟瀹＄敵璇?椹冲洖鍚庡彲閲嶆柊鐢宠)
CREATE TABLE IF NOT EXISTS mail_list_join_requests (
    id          BIGSERIAL   PRIMARY KEY,
    list_id     BIGINT      NOT NULL REFERENCES mail_lists(id) ON DELETE CASCADE,
    user_id     BIGINT      NOT NULL DEFAULT 0, -- 鐢宠浜?users.id;0=澶栭儴閭)
    email       TEXT        NOT NULL,           -- 鐢宠浜洪偖绠?鍙负澶栭儴鍦板潃)
    name        TEXT        NOT NULL DEFAULT '',-- 鐢宠浜哄鍚?鑷姤)
    reason      TEXT        NOT NULL DEFAULT '',-- 鍔犲叆鐞嗙敱
    status      TEXT        NOT NULL DEFAULT 'pending', -- pending / approved / rejected
    reviewed_by BIGINT      NOT NULL DEFAULT 0, -- 瀹℃壒浜?缇や富 users.id;0=鏈鎵?
    reviewed_at TIMESTAMPTZ NULL,               -- 瀹℃壒鏃堕棿(鏈鎵逛负 NULL)
    -- 鏍囧噯杞垹闄ゅ瓧娈?AGENTS.md 搂3.1)
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ NULL
);

-- 鍚屼竴閭欢缁勫悓涓€閭鐨勫緟瀹＄敵璇峰敮涓€(杞垹鍚庡彲閲嶆柊鐢宠)
CREATE UNIQUE INDEX IF NOT EXISTS idx_list_join_req_unique
    ON mail_list_join_requests (list_id, lower(email)) WHERE status = 'pending' AND NOT is_deleted;

-- 缇や富鎸夌粍鏌ョ敵璇?
CREATE INDEX IF NOT EXISTS idx_list_join_req_list_status
    ON mail_list_join_requests (list_id, status, created_at) WHERE NOT is_deleted;

-- 鐢ㄦ埛鏌ヨ鑷繁鐨勭敵璇风姸鎬?
CREATE INDEX IF NOT EXISTS idx_list_join_req_user
    ON mail_list_join_requests (user_id, status) WHERE NOT is_deleted;

COMMENT ON COLUMN mail_lists.owner_id IS '缇や富鐢ㄦ埛 ID(users.id;0=绠＄悊鍛樺垱寤虹殑绯荤粺閭欢缁?';
COMMENT ON COLUMN mail_lists.name IS '缇ゆ樉绀哄悕(缂虹渷鍙栧湴鍧€ local part)';

COMMENT ON TABLE mail_list_join_requests IS '閭欢缇ゅ姞鍏ョ敵璇疯〃(瀵规爣缃戞槗閭澶у笀);鐢ㄦ埛鎻愪氦鐢宠,缇や富瀹℃壒閫氳繃鍚庢垚涓烘垚鍛?;
COMMENT ON COLUMN mail_list_join_requests.id IS '鑷涓婚敭';
COMMENT ON COLUMN mail_list_join_requests.list_id IS '閭欢缁?ID(mail_lists.id)';
COMMENT ON COLUMN mail_list_join_requests.user_id IS '鐢宠浜虹敤鎴?ID(users.id;0=澶栭儴閭鍦板潃)';
COMMENT ON COLUMN mail_list_join_requests.email IS '鐢宠浜洪偖绠?鍙负澶栭儴鍦板潃,鎵瑰噯鍚庝綔涓烘垚鍛樺湴鍧€)';
COMMENT ON COLUMN mail_list_join_requests.name IS '鐢宠浜鸿嚜鎶ュ鍚?;
COMMENT ON COLUMN mail_list_join_requests.reason IS '鍔犲叆鐞嗙敱(鐢ㄦ埛濉啓)';
COMMENT ON COLUMN mail_list_join_requests.status IS '瀹℃壒鐘舵€?pending(寰呭)/approved(閫氳繃)/rejected(椹冲洖)';
COMMENT ON COLUMN mail_list_join_requests.reviewed_by IS '瀹℃壒浜虹敤鎴?ID(缇や富 users.id;0=鏈鎵?';
COMMENT ON COLUMN mail_list_join_requests.reviewed_at IS '瀹℃壒鏃堕棿(鏈鎵逛负 NULL)';
COMMENT ON COLUMN mail_list_join_requests.created_by IS '鍒涘缓浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN mail_list_join_requests.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_list_join_requests.updated_by IS '淇敼浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN mail_list_join_requests.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_list_join_requests.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN mail_list_join_requests.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺/鏈垹闄?';
COMMENT ON COLUMN mail_list_join_requests.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 074_mail_list_group_chat.sql
-- -------------------------
-- 074_mail_list_group_chat.sql:閭欢缇ゃ€屽井淇＄兢鍖栥€嶅崌绾?瀵规爣寰俊缇よ亰浣撻獙)銆?
-- 1) mail_lists 澧炲垪 announcement(缇ゅ叕鍛?缇や富鍙敼);
-- 2) 鏂板 mail_list_settings(姣忕敤鎴锋瘡缇よ缃?澶囨敞/鏈兢鏄电О/鍏嶆墦鎵?缃《/鏄剧ず鎴愬憳鏄电О/鍒犻櫎缇よ亰鏈湴闅愯棌);
-- 3) 鏂板 mail_list_mentions(@鎴愬憳鎻愰啋:缇ら偖浠朵腑 @ 鏌愭垚鍛樻椂鍐欏叆,瀹㈡埛绔搩閾涘睍绀?銆?

-- 缇ゅ叕鍛?缇や富鏉冮檺缁存姢,鎴愬憳鍙)
ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS announcement TEXT NOT NULL DEFAULT '';  -- 缇ゅ叕鍛?绌?鏃犲叕鍛?

COMMENT ON COLUMN mail_lists.announcement IS '缇ゅ叕鍛?缇や富缁存姢,鎴愬憳鍙;绌轰覆=鏃犲叕鍛?';

-- 姣忕敤鎴锋瘡缇ょ殑涓€у寲璁剧疆(瀵规爣寰俊缇よ亰璁剧疆:澶囨敞/鏄电О/鍏嶆墦鎵?缃《/鏄剧ず鏄电О/鍒犻櫎缇よ亰)
CREATE TABLE IF NOT EXISTS mail_list_settings (
    id             BIGSERIAL   PRIMARY KEY,
    list_id        BIGINT      NOT NULL REFERENCES mail_lists(id) ON DELETE CASCADE, -- 閭欢缇?ID
    user_id        BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,     -- 璁剧疆褰掑睘鐢ㄦ埛
    note           TEXT        NOT NULL DEFAULT '', -- 缇よ亰澶囨敞(浠呰嚜宸卞彲瑙?
    nickname       TEXT        NOT NULL DEFAULT '', -- 鎴戝湪鏈兢鐨勬樀绉?绌?鏄剧ず鍦板潃)
    mute           BOOLEAN     NOT NULL DEFAULT FALSE, -- 娑堟伅鍏嶆墦鎵?鏂扮兢閭欢涓嶅啀浜х敓閾冮摏鎻愰啋)
    pinned         BOOLEAN     NOT NULL DEFAULT FALSE, -- 缃《鑱婂ぉ(缇ゅ垪琛ㄧ疆椤跺睍绀?
    show_nickname  BOOLEAN     NOT NULL DEFAULT FALSE, -- 鏄剧ず缇ゆ垚鍛樻樀绉?鎴愬憳鍒楄〃灞曠ず鏄电О浼樺厛浜庡湴鍧€)
    hidden         BOOLEAN     NOT NULL DEFAULT FALSE, -- 鍒犻櫎缇よ亰(鏈湴闅愯棌,缇や粛瀛樺湪)
    -- 鏍囧噯杞垹闄ゅ瓧娈?AGENTS.md 搂3.1)
    created_by     BIGINT      NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     BIGINT      NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted     BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by     BIGINT      NOT NULL DEFAULT 0,
    deleted_at     TIMESTAMPTZ NULL
);

-- 姣忕敤鎴锋瘡缇ゅ敮涓€涓€琛岃缃?杞垹鍚庡彲閲嶅缓)
CREATE UNIQUE INDEX IF NOT EXISTS idx_list_settings_unique
    ON mail_list_settings (list_id, user_id) WHERE NOT is_deleted;

-- 鎸夌敤鎴锋煡璇㈠叾鍏ㄩ儴缇ょ殑璁剧疆(缇ゅ垪琛ㄦ覆鏌?
CREATE INDEX IF NOT EXISTS idx_list_settings_user
    ON mail_list_settings (user_id, pinned DESC, updated_at DESC) WHERE NOT is_deleted;

-- @鎴愬憳鎻愰啋:缇ら偖浠跺懡涓?X-Mawt-Mentions 澶存椂,涓鸿 @ 鐨勬湰鍦版垚鍛樺啓鍏ヤ竴鏉℃彁閱?
CREATE TABLE IF NOT EXISTS mail_list_mentions (
    id           BIGSERIAL   PRIMARY KEY,
    list_id      BIGINT      NOT NULL REFERENCES mail_lists(id) ON DELETE CASCADE, -- 閭欢缇?ID
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,     -- 琚?@ 鐨勭敤鎴?
    from_address TEXT        NOT NULL, -- 鍙戜欢浜哄畬鏁村湴鍧€
    subject      TEXT        NOT NULL DEFAULT '', -- 閭欢涓婚
    read_at      TIMESTAMPTZ NULL,     -- 宸茶鏃堕棿(鏈涓?NULL)
    -- 鏍囧噯杞垹闄ゅ瓧娈?AGENTS.md 搂3.1)
    created_by   BIGINT      NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by   BIGINT      NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted   BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by   BIGINT      NOT NULL DEFAULT 0,
    deleted_at   TIMESTAMPTZ NULL
);

-- 閾冮摏鏈瑙掓爣:鎸夌敤鎴锋煡鏈鎻愰啋
CREATE INDEX IF NOT EXISTS idx_list_mentions_user_unread
    ON mail_list_mentions (user_id, read_at) WHERE NOT is_deleted AND read_at IS NULL;

-- 缇ょ淮搴﹀€掑簭娴忚(娓呯┖/璋冭瘯鐢?
CREATE INDEX IF NOT EXISTS idx_list_mentions_list
    ON mail_list_mentions (list_id, created_at DESC) WHERE NOT is_deleted;

COMMENT ON TABLE mail_list_settings IS '閭欢缇や釜鎬у寲璁剧疆(姣忕敤鎴锋瘡缇や竴琛?瀵规爣寰俊缇よ亰璁剧疆)';
COMMENT ON COLUMN mail_list_settings.id IS '鑷涓婚敭';
COMMENT ON COLUMN mail_list_settings.list_id IS '閭欢缇?ID(mail_lists.id)';
COMMENT ON COLUMN mail_list_settings.user_id IS '璁剧疆褰掑睘鐢ㄦ埛(users.id)';
COMMENT ON COLUMN mail_list_settings.note IS '缇よ亰澶囨敞(浠呰嚜宸卞彲瑙?濡?椤圭洰A缇?';
COMMENT ON COLUMN mail_list_settings.nickname IS '鎴戝湪鏈兢鐨勬樀绉?绌?鏄剧ず閭鍦板潃)';
COMMENT ON COLUMN mail_list_settings.mute IS '娑堟伅鍏嶆墦鎵?寮€鍚悗璇ョ兢鏂伴偖浠朵笉鍐嶄骇鐢熼搩閾涙彁閱?';
COMMENT ON COLUMN mail_list_settings.pinned IS '缃《鑱婂ぉ(缇ゅ垪琛ㄧ疆椤跺睍绀?';
COMMENT ON COLUMN mail_list_settings.show_nickname IS '鏄剧ず缇ゆ垚鍛樻樀绉?鎴愬憳鍒楄〃鏄电О浼樺厛浜庡湴鍧€)';
COMMENT ON COLUMN mail_list_settings.hidden IS '鍒犻櫎缇よ亰(鏈湴闅愯棌,缇や粛瀛樺湪,閲嶆柊鎼滅储鍙姞鍏?';
COMMENT ON COLUMN mail_list_settings.created_by IS '鍒涘缓浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN mail_list_settings.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_list_settings.updated_by IS '淇敼浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN mail_list_settings.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_list_settings.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN mail_list_settings.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺/鏈垹闄?';
COMMENT ON COLUMN mail_list_settings.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

COMMENT ON TABLE mail_list_mentions IS '@鎴愬憳鎻愰啋:缇ら偖浠朵腑 @ 鏌愭垚鍛樻椂鍐欏叆涓€鏉?瀹㈡埛绔搩閾涘睍绀?;
COMMENT ON COLUMN mail_list_mentions.id IS '鑷涓婚敭';
COMMENT ON COLUMN mail_list_mentions.list_id IS '閭欢缇?ID(mail_lists.id)';
COMMENT ON COLUMN mail_list_mentions.user_id IS '琚?@ 鐨勭敤鎴?users.id)';
COMMENT ON COLUMN mail_list_mentions.from_address IS '鍙戜欢浜哄畬鏁村湴鍧€';
COMMENT ON COLUMN mail_list_mentions.subject IS '閭欢涓婚(閾冮摏灞曠ず鐢?';
COMMENT ON COLUMN mail_list_mentions.read_at IS '宸茶鏃堕棿(鏈涓?NULL)';
COMMENT ON COLUMN mail_list_mentions.created_by IS '鍒涘缓浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN mail_list_mentions.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_list_mentions.updated_by IS '淇敼浜?users.id;0=绯荤粺)';
COMMENT ON COLUMN mail_list_mentions.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_list_mentions.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN mail_list_mentions.deleted_by IS '鍒犻櫎浜?users.id;0=绯荤粺/鏈垹闄?';
COMMENT ON COLUMN mail_list_mentions.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 075_thread_default_expanded.sql
-- -------------------------
-- 閭欢鍒楄〃锛氫細璇濊仛鍚堥粯璁ゅ睍寮€/鎶樺彔(杩涘叆涓婚〉/鍒锋柊鍚庝繚鎸?
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS thread_default_expanded BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN user_prefs.thread_default_expanded IS '閭欢鍒楄〃锛氫細璇濋粯璁ゅ睍寮€(FALSE=榛樿鎶樺彔)';

-- -------------------------
-- 076_account_default_collapsed.sql
-- -------------------------
-- 渚ф爮锛氶偖绠辫处鎴烽粯璁ゆ姌鍙?鏈湴璐﹀彿 + 澶栭儴璐﹀彿鑺傜偣杩涘叆鏃堕粯璁ゆ姌鍙?
ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS account_default_collapsed BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN user_prefs.account_default_collapsed IS '渚ф爮锛氶偖绠辫处鎴烽粯璁ゆ姌鍙?FALSE=榛樿灞曞紑)';

-- -------------------------
-- 077_backup_trusted_email.sql
-- -------------------------
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS backup_trusted_email TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN users.backup_trusted_email IS '澶囩敤淇′换閭锛岀敤浜庨獙璇佺爜鐧诲綍涓庡瘑鐮佹壘鍥?;
COMMENT ON COLUMN email_verify_codes.purpose IS '楠岃瘉鐮佺敤閫旓細register銆乴ogin 鎴栨寜鐢ㄦ埛涓庢Ы浣嶉殧绂荤殑 trusted_email';

-- -------------------------
-- 078_access_session_binding.sql
-- -------------------------
-- Bind access tokens to revocable server-side sessions.
ALTER TABLE user_sessions
    ADD COLUMN IF NOT EXISTS access_jti_hash TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_user_sessions_access_jti
    ON user_sessions (user_id, access_jti_hash)
    WHERE NOT is_deleted AND revoked_at IS NULL;

COMMENT ON COLUMN user_sessions.access_jti_hash IS 'SHA-256 of the active access-token session identifier';

-- -------------------------
-- 079_mail_list_member_limit.sql
-- -------------------------
-- 079_mail_list_member_limit.sql:璐︽埛绾у崟涓偖浠剁兢鎴愬憳涓婇檺銆?-- NULL=绯荤粺榛樿 100锛?=涓嶉檺锛?0=鍏蜂綋浜烘暟銆?
ALTER TABLE users ADD COLUMN IF NOT EXISTS max_mail_list_members INT NULL;

COMMENT ON COLUMN users.max_mail_list_members IS '鍗曚釜閭欢缇ゆ垚鍛樹笂闄?NULL=绯荤粺榛樿100,0=涓嶉檺)';

-- -------------------------
-- 080_group_invites_notifications.sql
-- -------------------------
-- 080_group_invites_notifications.sql:閭欢缇ら個璇?绠＄悊鍛?鍏ョ兢瀹℃牳涓庢寔涔呭寲瀹㈡埛绔€氱煡銆?
ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS join_approval_required BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE mail_list_members
    ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'member';

UPDATE mail_list_members m
SET role = 'owner', updated_by = l.owner_id, updated_at = now()
FROM mail_lists l
JOIN users u ON u.id = l.owner_id AND NOT u.is_deleted
JOIN domains d ON d.id = u.domain_id AND NOT d.is_deleted
WHERE m.list_id = l.id
  AND lower(m.address) = lower(u.local_part || '@' || d.name)
  AND m.role <> 'owner'
  AND NOT m.is_deleted
  AND NOT l.is_deleted;

CREATE TABLE IF NOT EXISTS mail_list_invitations (
    id              BIGSERIAL PRIMARY KEY,
    list_id         BIGINT NOT NULL REFERENCES mail_lists(id),
    inviter_id      BIGINT NOT NULL,
    invitee_email   TEXT NOT NULL DEFAULT '',
    token_hash      TEXT NOT NULL,
    bypass_approval BOOLEAN NOT NULL DEFAULT FALSE,
    status          TEXT NOT NULL DEFAULT 'pending',
    accepted_by     BIGINT NOT NULL DEFAULT 0,
    accepted_at     TIMESTAMPTZ NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_by      BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted      BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by      BIGINT NOT NULL DEFAULT 0,
    deleted_at      TIMESTAMPTZ NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_mail_list_invitation_token
    ON mail_list_invitations(token_hash) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_mail_list_invitation_list
    ON mail_list_invitations(list_id, status, created_at DESC) WHERE NOT is_deleted;

CREATE TABLE IF NOT EXISTS user_notifications (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id),
    kind        TEXT NOT NULL,
    title       TEXT NOT NULL,
    content     TEXT NOT NULL DEFAULT '',
    action_url  TEXT NOT NULL DEFAULT '',
    read_at     TIMESTAMPTZ NULL,
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_user_notifications_user
    ON user_notifications(user_id, created_at DESC) WHERE NOT is_deleted;

COMMENT ON COLUMN mail_lists.join_approval_required IS '鏅€氭垚鍛橀個璇锋垨鍏紑閭€璇峰姞鍏ユ椂鏄惁闇€瑕佺兢涓?绠＄悊鍛樺鎵?;
COMMENT ON COLUMN mail_list_members.role IS '缇よ鑹?owner=缇や富/admin=缇ょ鐞嗗憳/member=鏅€氭垚鍛?;
COMMENT ON TABLE mail_list_invitations IS '閭欢缇ら個璇?浠呭瓨閭€璇蜂护鐗屽搱甯?鎺ュ彈鍚庢寜閭€璇蜂汉瑙掕壊鍜岀兢璁剧疆鍐冲畾鐩存帴鍔犲叆鎴栬繘鍏ュ鏍?;
COMMENT ON COLUMN mail_list_invitations.id IS '涓婚敭';
COMMENT ON COLUMN mail_list_invitations.list_id IS '閭欢缇?ID';
COMMENT ON COLUMN mail_list_invitations.inviter_id IS '閭€璇蜂汉鐢ㄦ埛 ID';
COMMENT ON COLUMN mail_list_invitations.invitee_email IS '鎸囧畾鍙楅個閭;绌鸿〃绀烘寔閾炬帴鐨勭櫥褰曠敤鎴峰彲鎺ュ彈';
COMMENT ON COLUMN mail_list_invitations.token_hash IS '閭€璇蜂护鐗?SHA-256 鍝堝笇';
COMMENT ON COLUMN mail_list_invitations.bypass_approval IS '閭€璇风敱缇や富/缇ょ鐞嗗憳鍙戣捣鏃朵负 TRUE';
COMMENT ON COLUMN mail_list_invitations.status IS 'pending/accepted/reviewing/expired';
COMMENT ON COLUMN mail_list_invitations.accepted_by IS '鎺ュ彈閭€璇风殑鐢ㄦ埛 ID';
COMMENT ON COLUMN mail_list_invitations.accepted_at IS '鎺ュ彈鏃堕棿';
COMMENT ON COLUMN mail_list_invitations.expires_at IS '閭€璇疯繃鏈熸椂闂?;
COMMENT ON COLUMN mail_list_invitations.created_by IS '鍒涘缓浜?;
COMMENT ON COLUMN mail_list_invitations.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN mail_list_invitations.updated_by IS '淇敼浜?;
COMMENT ON COLUMN mail_list_invitations.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN mail_list_invitations.is_deleted IS '杞垹闄ゆ爣璁?;
COMMENT ON COLUMN mail_list_invitations.deleted_by IS '鍒犻櫎浜?;
COMMENT ON COLUMN mail_list_invitations.deleted_at IS '鍒犻櫎鏃堕棿';
COMMENT ON TABLE user_notifications IS '瀹㈡埛绔寔涔呭寲閫氱煡,宸茶鍚庝繚鐣?鐢ㄦ埛鍙蒋鍒犻櫎';
COMMENT ON COLUMN user_notifications.id IS '涓婚敭';
COMMENT ON COLUMN user_notifications.user_id IS '鎺ユ敹鐢ㄦ埛 ID';
COMMENT ON COLUMN user_notifications.kind IS '閫氱煡绫诲瀷:new_mail/login_alert/group_invite/calendar/task/system';
COMMENT ON COLUMN user_notifications.title IS '閫氱煡鏍囬';
COMMENT ON COLUMN user_notifications.content IS '閫氱煡姝ｆ枃';
COMMENT ON COLUMN user_notifications.action_url IS '瀹㈡埛绔搷浣滈摼鎺?;
COMMENT ON COLUMN user_notifications.read_at IS '宸茶鏃堕棿';
COMMENT ON COLUMN user_notifications.created_by IS '鍒涘缓浜?;
COMMENT ON COLUMN user_notifications.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN user_notifications.updated_by IS '淇敼浜?;
COMMENT ON COLUMN user_notifications.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN user_notifications.is_deleted IS '杞垹闄ゆ爣璁?;
COMMENT ON COLUMN user_notifications.deleted_by IS '鍒犻櫎浜?;
COMMENT ON COLUMN user_notifications.deleted_at IS '鍒犻櫎鏃堕棿';

-- -------------------------
-- 081_search_filters.sql
-- -------------------------
-- 081_search_filters.sql:楂樼骇鎼滅储杩囨护鏉′欢(V5 璺嚎鍥?銆?鍘嗗彶缂栧彿 021,閲嶅懡鍚嶄互娑堥櫎閲嶅缂栧彿)
-- 1) mail_messages 澧炲姞 has_attachment(鏄惁鍚檮浠?,渚涙悳绱㈡寜銆屾湁鏃犻檮浠躲€嶈繃婊?
--    铏氭嫙瑙嗗浘(鏈/鏄熸爣)鏌ヨ琛ラ儴鍒嗙储寮曘€?

ALTER TABLE mail_messages ADD COLUMN IF NOT EXISTS has_attachment BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_messages.has_attachment IS '鏄惁鍚檮浠?鍏ュ簱鏃剁敱 MIME 瑙ｆ瀽鍒ゅ畾,渚涙悳绱㈣繃婊?';

-- 铏氭嫙瑙嗗浘鏌ヨ绱㈠紩:鏈瑙嗗浘鎸夌敤鎴?+ 鏈杩囨护
CREATE INDEX IF NOT EXISTS idx_mail_user_unread ON mail_messages (user_id, date DESC) WHERE NOT is_read AND NOT is_deleted;
-- 鏄熸爣瑙嗗浘鎸夌敤鎴?+ 鏄熸爣杩囨护
CREATE INDEX IF NOT EXISTS idx_mail_user_starred ON mail_messages (user_id, date DESC) WHERE starred AND NOT is_deleted;

-- -------------------------
-- 082_notify_prefs.sql
-- -------------------------
-- 082_notify_prefs.sql:鏂伴偖浠堕€氱煡鍋忓ソ鎸佷箙鍖?V5 璺嚎鍥?銆?鍘嗗彶缂栧彿 022,閲嶅懡鍚嶄互娑堥櫎閲嶅缂栧彿)
-- 閫氱煡寮€鍏充粠 localStorage 杩佺Щ鍒版湇鍔＄ UserPrefs,澶氱鍚屾銆?

ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS notify_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS notify_sound BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN user_prefs.notify_enabled IS '鏂伴偖浠舵闈㈤€氱煡寮€鍏?娴忚鍣ㄥ悗鍙版椂寮圭郴缁熼€氱煡)';
COMMENT ON COLUMN user_prefs.notify_sound IS '鏂伴偖浠舵彁绀洪煶寮€鍏?Web Audio 鐭煶)';

-- -------------------------
-- 083_mail_auto_rules.sql
-- -------------------------
-- 043: 鑷姩鍥炲/杞彂澶氳鍒欏紩鎿?瀵规爣缃戞槗閭澶у笀)
-- mail_auto_rules:姣忕敤鎴峰鏉?reply/forward 瑙勫垯,甯︾敓鏁堟椂闂寸獥
CREATE TABLE IF NOT EXISTS mail_auto_rules (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL DEFAULT 'reply',   -- reply / forward
    enabled    BOOLEAN     NOT NULL DEFAULT TRUE,
    target     TEXT        NOT NULL DEFAULT '',        -- forward 鐩爣鍦板潃
    subject    TEXT        NOT NULL DEFAULT '',        -- reply 涓婚(绌?Re: 鍘熶富棰?
    body       TEXT        NOT NULL DEFAULT '',        -- reply 姝ｆ枃
    start_at   TIMESTAMPTZ NULL,                       -- 鐢熸晥寮€濮?NULL=涓嶉檺)
    end_at     TIMESTAMPTZ NULL,                       -- 鐢熸晥缁撴潫(NULL=涓嶉檺)
    created_by BIGINT      NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT      NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by BIGINT      NOT NULL DEFAULT 0,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_mail_auto_rules_user
    ON mail_auto_rules(user_id) WHERE NOT is_deleted;

COMMENT ON TABLE  mail_auto_rules IS '鑷姩鍥炲/杞彂澶氳鍒?鏃堕棿绐?鍚敤寮€鍏?鏀朵俊鍏ュ簱鎸傞挬)';
COMMENT ON COLUMN mail_auto_rules.kind IS '瑙勫垯绫诲瀷:reply=鑷姩鍥炲,forward=鑷姩杞彂';
COMMENT ON COLUMN mail_auto_rules.target IS 'forward 鐩爣鍦板潃';
COMMENT ON COLUMN mail_auto_rules.start_at IS '鐢熸晥寮€濮嬫椂闂?NULL=涓嶉檺)';
COMMENT ON COLUMN mail_auto_rules.end_at IS '鐢熸晥缁撴潫鏃堕棿(NULL=涓嶉檺)';

-- mail_auto_rule_log:鍘婚噸鏃ュ織(姣忚鍒欐瘡鍙戜欢浜烘瘡鏃ヤ竴娆?;绾拷鍔犲瀷鏃ュ織琛?
-- 鎸?搂3.1 渚嬪璞佸厤杞垹闄ゅ叓瀛楁(浠呬繚鐣?created_at),鍞竴绱㈠紩瀹炵幇鍘婚噸銆?
CREATE TABLE IF NOT EXISTS mail_auto_rule_log (
    id         BIGSERIAL PRIMARY KEY,
    rule_id    BIGINT      NOT NULL REFERENCES mail_auto_rules(id) ON DELETE CASCADE,
    sender     TEXT        NOT NULL,
    day        DATE        NOT NULL DEFAULT CURRENT_DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_auto_rule_log_dedup
    ON mail_auto_rule_log(rule_id, lower(sender), day);

COMMENT ON TABLE mail_auto_rule_log IS '鑷姩瑙勫垯鍘婚噸鏃ュ織(姣忚鍒欐瘡鍙戜欢浜烘瘡鏃ヤ粎瑙﹀彂涓€娆?';

-- -------------------------
-- 084_service_agreements.sql
-- -------------------------
-- 084_service_agreements.sql:鏈嶅姟鍗忚(鏈嶅姟鏉℃/闅愮鏀跨瓥绛?绠＄悊銆?鍘嗗彶缂栧彿 055,閲嶅懡鍚嶄互娑堥櫎閲嶅缂栧彿)
-- 绠＄悊绔嚜瀹氫箟缁存姢鍗忚鍚嶇О銆佸唴瀹广€佹樉绀洪『搴忋€佸惎鐢ㄧ姸鎬?瀹㈡埛绔€屽叧浜庢垜浠€嶉〉鎸?
-- 椤哄簭灞曠ず鍚敤涓殑鍗忚,鐐瑰嚮璺宠浆鍏紑 HTML 椤甸潰 /agreements/{id}銆?

CREATE TABLE IF NOT EXISTS service_agreements (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL,               -- 鍗忚鍚嶇О(濡傘€屾湇鍔℃潯娆俱€嶃€岄殣绉佹斂绛栥€?
    content     TEXT NOT NULL DEFAULT '',    -- 鍗忚鍐呭(绾枃鏈?鍏紑椤垫寜娈佃惤娓叉煋)
    sort_order  INT NOT NULL DEFAULT 0,      -- 鏄剧ず椤哄簭(灏忓湪鍓?
    is_enabled  BOOLEAN NOT NULL DEFAULT TRUE, -- 鏄惁鍚敤(鍏抽棴鍚庡鎴风涓庡叕寮€椤典笉灞曠ず)
    created_by  BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

-- 杞垹闄ょ害瀹?涓氬姟鍞竴绾︽潫鏀逛负閮ㄥ垎绱㈠紩,杞垹鍚庡彲閲嶅缓鍚屽悕鍗忚
CREATE UNIQUE INDEX IF NOT EXISTS uq_service_agreements_name
    ON service_agreements(name) WHERE NOT is_deleted;

CREATE INDEX IF NOT EXISTS idx_service_agreements_order
    ON service_agreements(is_enabled, sort_order, id) WHERE NOT is_deleted;

COMMENT ON TABLE service_agreements IS '鏈嶅姟鍗忚:绠＄悊绔淮鎶ょ殑鏉℃/鏀跨瓥,瀹㈡埛绔叧浜庨〉灞曠ず骞惰烦杞叕寮€ HTML 椤甸潰';
COMMENT ON COLUMN service_agreements.id IS '涓婚敭';
COMMENT ON COLUMN service_agreements.name IS '鍗忚鍚嶇О(濡傘€屾湇鍔℃潯娆俱€嶃€岄殣绉佹斂绛栥€?,灞曠ず涓庡敮涓€绾︽潫鐢?;
COMMENT ON COLUMN service_agreements.content IS '鍗忚鍐呭(绾枃鏈琛?鍏紑椤佃浆涔夊悗鎸夋钀芥覆鏌?';
COMMENT ON COLUMN service_agreements.sort_order IS '鏄剧ず椤哄簭(灏忓湪鍓?';
COMMENT ON COLUMN service_agreements.is_enabled IS '鏄惁鍚敤:TRUE=瀹㈡埛绔笌鍏紑椤靛睍绀?FALSE=闅愯棌';
COMMENT ON COLUMN service_agreements.created_by IS '鍒涘缓浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN service_agreements.created_at IS '鍒涘缓鏃堕棿';
COMMENT ON COLUMN service_agreements.updated_by IS '淇敼浜?users.id;0 琛ㄧず绯荤粺鑷姩)';
COMMENT ON COLUMN service_agreements.updated_at IS '淇敼鏃堕棿';
COMMENT ON COLUMN service_agreements.is_deleted IS '鏄惁鍒犻櫎:TRUE=宸插垹闄?FALSE=鏈垹闄?;
COMMENT ON COLUMN service_agreements.deleted_by IS '鍒犻櫎浜?users.id;0 琛ㄧず绯荤粺鑷姩/鏈垹闄?';
COMMENT ON COLUMN service_agreements.deleted_at IS '鍒犻櫎鏃堕棿(鏈垹闄や负 NULL)';

-- -------------------------
-- 085_cloud_folders.sql
-- -------------------------
-- 085_cloud_folders.sql:浜戞枃浠舵枃浠跺す鏋舵瀯銆?鍘嗗彶缂栧彿 057,閲嶅懡鍚嶄互娑堥櫎閲嶅缂栧彿)
-- 鏀寔鐢ㄦ埛鍦ㄤ簯绌洪棿涓垱寤烘枃浠跺す褰掔被鏂囦欢;鏂囦欢澶规敮鎸佸祵濂?parent_id),涓€鏈熷墠绔寜涓€绾?闈㈠寘灞戝睍绀恒€?

CREATE TABLE IF NOT EXISTS cloud_folders (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    parent_id   BIGINT      NULL REFERENCES cloud_folders(id),
    name        TEXT        NOT NULL,
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT      NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_deleted  BOOLEAN     NOT NULL DEFAULT FALSE,
    deleted_by  BIGINT      NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ
);

ALTER TABLE cloud_files ADD COLUMN IF NOT EXISTS folder_id BIGINT NULL REFERENCES cloud_folders(id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_cloud_folders_name
    ON cloud_folders (user_id, COALESCE(parent_id, 0), name) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_cloud_folders_user_parent
    ON cloud_folders (user_id, parent_id) WHERE NOT is_deleted;
CREATE INDEX IF NOT EXISTS idx_cloud_files_folder
    ON cloud_files (folder_id) WHERE NOT is_deleted;

COMMENT ON TABLE cloud_folders IS '浜戞枃浠舵枃浠跺す(鏀寔涓€绾?宓屽)';
COMMENT ON COLUMN cloud_folders.user_id IS '鎵€鏈夎€?users.id)';
COMMENT ON COLUMN cloud_folders.parent_id IS '鐖舵枃浠跺す(NULL=鏍圭洰褰?';
COMMENT ON COLUMN cloud_folders.name IS '鏂囦欢澶瑰悕绉?;
COMMENT ON COLUMN cloud_files.folder_id IS '鎵€灞炴枃浠跺す(cloud_folders.id)';

-- -------------------------
-- 086_user_protocol_prefs.sql
-- -------------------------
-- 086_user_protocol_prefs.sql:鐢ㄦ埛绾у崗璁闂紑鍏?瀵规爣缃戞槗閭銆孭OP3/SMTP/IMAP銆嶈缃〉)銆?鍘嗗彶缂栧彿 061,閲嶅懡鍚嶄互娑堥櫎閲嶅缂栧彿)
-- imap_enabled:鏄惁鍏佽璇ョ敤鎴烽€氳繃 IMAP 瀹㈡埛绔闂偖绠?榛樿 TRUE=鍏佽)銆?
-- pop3_enabled:鏄惁鍏佽璇ョ敤鎴烽€氳繃 POP3 瀹㈡埛绔笅杞介偖浠?榛樿 TRUE=鍏佽)銆?
-- 娉?SMTP 鎻愪氦绔笉鍋氱敤鎴风骇绂佺敤(Webmail 鍙戜俊鍚屾牱璧?SMTP,绂佺敤浼氬鑷存棤娉曞彂淇?銆?

ALTER TABLE user_prefs
    ADD COLUMN IF NOT EXISTS imap_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS pop3_enabled BOOLEAN NOT NULL DEFAULT TRUE;

COMMENT ON COLUMN user_prefs.imap_enabled IS '鏄惁鍏佽閫氳繃 IMAP 瀹㈡埛绔闂偖绠?TRUE=鍏佽(榛樿),FALSE=绂佺敤';
COMMENT ON COLUMN user_prefs.pop3_enabled IS '鏄惁鍏佽閫氳繃 POP3 瀹㈡埛绔笅杞介偖浠?TRUE=鍏佽(榛樿),FALSE=绂佺敤';

-- -------------------------
-- 087_session_device_info.sql
-- -------------------------
-- 087_session_device_info.sql:鐧诲綍璁惧澧炲己(璁惧鎸囩汗 + 瀹㈡埛绔В鏋?+ 鍦扮悊浣嶇疆)銆?鍘嗗彶缂栧彿 067,閲嶅懡鍚嶄互娑堥櫎閲嶅缂栧彿)

-- 1) 鏂板鍒?璁惧鎸囩汗銆佽嚜鍔ㄨ澶囧悕銆佸鎴风瑙ｆ瀽銆佸湴鐞嗕綅缃?
ALTER TABLE user_sessions
    ADD COLUMN IF NOT EXISTS device_id   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS device_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS client_type TEXT NOT NULL DEFAULT 'web',
    ADD COLUMN IF NOT EXISTS client_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS os_name     TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS location    TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN user_sessions.device_id   IS '鍓嶇鐢熸垚鐨勮澶?UUID(Web 绔?;闈?Web 绔负绌?;
COMMENT ON COLUMN user_sessions.device_name IS '鑷姩鐢熸垚鐨勮澶囧悕,濡?Chrome on Windows';
COMMENT ON COLUMN user_sessions.client_type IS '瀹㈡埛绔被鍨? web / desktop / mobile / tablet';
COMMENT ON COLUMN user_sessions.client_name IS '娴忚鍣ㄦ垨瀹㈡埛绔悕绉?濡?Chrome 131';
COMMENT ON COLUMN user_sessions.os_name     IS '鎿嶄綔绯荤粺,濡?Windows 11';
COMMENT ON COLUMN user_sessions.location    IS 'IP 鍦扮悊浣嶇疆,濡?涓浗, 姹熻嫃, 鏃犻敗';

-- 2) 鍒犻櫎鏃х殑 IP+UA 鍞竴绱㈠紩(宸茶 device_id 鍙栦唬)
DROP INDEX IF EXISTS uq_sessions_user_device_active;

-- 3) 鏂扮殑 device_id 鍞竴绱㈠紩:鍚屼竴鐢ㄦ埛 + 鍚屼竴 device_id 鏈€澶氫竴鏉℃椿璺冧細璇?
--    浠呯害鏉?device_id != '' 鐨勮(闈?Web 绔?device_id 涓虹┖,涓嶅彈姝ょ害鏉?
CREATE UNIQUE INDEX IF NOT EXISTS uq_sessions_device_id_active
    ON user_sessions (user_id, device_id)
    WHERE device_id != '' AND revoked_at IS NULL AND NOT is_deleted;

COMMENT ON INDEX uq_sessions_device_id_active IS '鍚屼竴鐢ㄦ埛鍚屼竴璁惧(Web绔?鏈€澶氫竴鏉℃椿璺冧細璇?;

-- -------------------------
-- 088_mail_list_group_management.sql
-- -------------------------
-- 088_mail_list_group_management.sql:閭欢缇ゃ€岀兢绠＄悊銆?缇ゅ悕淇敼鏉冮檺寮€鍏?浠呯兢涓?缇ょ鐞嗗憳鍙敼鍚?銆?

ALTER TABLE mail_lists
    ADD COLUMN IF NOT EXISTS rename_by_manager_only BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN mail_lists.rename_by_manager_only IS '浠呯兢涓?缇ょ鐞嗗憳鍙慨鏀圭兢鑱婂悕绉?TRUE=寮€鍚?FALSE=鍏ㄤ綋鎴愬憳鍙敼;缇ゅ叕鍛婁粛浠呯兢涓?缇ょ鐞嗗憳鍙敼)';

-- -------------------------
-- 089_organize_prefs.sql
-- -------------------------
-- 鏁寸悊鍋忓ソ:鏀跺埌鏂伴偖浠舵椂鑷姩绛涢€夐噸瑕侀偖浠?/ 鑷姩鍒嗙被鎵撴爣(鍒楄〃椤舵爮銆屾暣鐞嗐€嶈彍鍗曞紑鍏?
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS organize_auto_filter_important BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS organize_auto_classify_label BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN user_prefs.organize_auto_filter_important IS '鏁寸悊:鏀跺埌鏂伴偖浠舵椂鑷姩绛涢€夐噸瑕侀偖浠?鏄熸爣鑱旂郴浜烘垨鍙戜欢鏂归珮浼樺厛绾ц嚜鍔ㄦ爣绾㈡棗)';
COMMENT ON COLUMN user_prefs.organize_auto_classify_label IS '鏁寸悊:鏀跺埌鏂伴偖浠舵椂鑷姩鍒嗙被鎵撴爣(鏉ヤ俊 label 瑙勫垯鎬诲紑鍏?';

COMMIT;
