package smtp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/antispam"
	"github.com/mawtemail/mawtemail/internal/dmarc"
	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/events"
	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/queue"
	"github.com/mawtemail/mawtemail/internal/storage"
	"github.com/mawtemail/mawtemail/internal/store"
)

// ErrLocalUserNotFound 表示收件人是本地域但不存在的用户。
var ErrLocalUserNotFound = errors.New("本地收件人不存在")

// maxDeliveryExpansion 是单封邮件投递链(别名/邮件组嵌套)的最大展开数,
// 防超大嵌套组风暴。
const maxDeliveryExpansion = 1000

// ErrNotLocal 表示收件人不在本地域(队列回退外部 MX 投递)。
var ErrNotLocal = errors.New("非本地域")

// ErrVirusFound 表示邮件命中病毒扫描(投递管道拒收)。
type VirusError struct {
	Virus string
}

func (e *VirusError) Error() string { return "邮件包含病毒: " + e.Virus }

// Router 是邮件投递路由:本地域投递到 Maildir,外域进入外发队列,
// 发件人为本地用户时保存副本到其发件箱。
type Router struct {
	store    *store.Store
	storage  *storage.Storage
	queue    *queue.Queue
	bus      *events.Bus
	logger   *slog.Logger
	hostname string
	// scanner 非空时,本地投递前对邮件全文做病毒扫描;命中返回 VirusError。
	scanner             func(ctx context.Context, data []byte) (string, error)
	antivirusFailClosed bool
	// rbls 非空时,未认证外部连接的邮件在投递前查 DNSBL,命中即入 Spam 文件夹。
	rbls []string
}

// NewRouter 创建投递路由。bus 可为 nil(不发布实时事件)。
func NewRouter(st *store.Store, s *storage.Storage, q *queue.Queue, hostname string, logger *slog.Logger, bus *events.Bus) *Router {
	return &Router{store: st, storage: s, queue: q, bus: bus, logger: logger, hostname: hostname}
}

// EnqueueScheduled 把邮件按定时时间加入外发队列(本地/外域统一走队列延迟投递),返回任务 ID。
func (r *Router) EnqueueScheduled(ctx context.Context, from, rcpt string, data []byte, sendAt time.Time) (int64, error) {
	return r.queue.Enqueue(ctx, from, rcpt, data, &sendAt)
}

// SendSystemMail 发送系统邮件(忘记密码等),直接入队投递。
func (r *Router) SendSystemMail(ctx context.Context, from, to string, data []byte) error {
	_, err := r.queue.Enqueue(ctx, from, to, data, nil)
	return err
}

// SaveSentCopy 为本地发件人保存已发送副本(定时发送等延迟投递场景,发信时立即留底)。
func (r *Router) SaveSentCopy(ctx context.Context, from string, data []byte) {
	r.saveToSent(ctx, from, data)
}

// SetAntivirus 设置病毒扫描器(非空时本地投递前扫描;clamd 不可达由扫描器返回错误,
// 调用方决定放行或拒收)。
func (r *Router) SetAntivirus(scanner func(ctx context.Context, data []byte) (string, error), failClosed bool) {
	r.scanner = scanner
	r.antivirusFailClosed = failClosed
}

// scanMessage 每封邮件只扫描一次。病毒命中永久拒收;扫描器异常按配置放行或临时失败。
func (r *Router) scanMessage(ctx context.Context, data []byte) error {
	if r.scanner == nil {
		return nil
	}
	virus, err := r.scanner(ctx, data)
	if virus != "" {
		return &VirusError{Virus: virus}
	}
	if err != nil {
		if r.logger != nil {
			r.logger.Warn("病毒扫描失败", "error", err, "fail_closed", r.antivirusFailClosed)
		}
		if r.antivirusFailClosed {
			return fmt.Errorf("病毒扫描服务不可用: %w", err)
		}
	}
	return nil
}

// SetDNSBL 设置 DNS 黑名单列表(非空时,来自外部 IP 的未认证邮件投递前查黑名单)。
func (r *Router) SetDNSBL(rbls []string) {
	r.rbls = rbls
}

// DeliverLocalOnly 投递到本地收件人(定时/延迟发送的队列投递路径):
// 收件人非本地域返回 ErrNotLocal,由队列回退外部 MX 投递;
// 本地投递不保存 Sent 副本(发信时已留底)。
func (r *Router) DeliverLocalOnly(ctx context.Context, from, rcpt string, data []byte) error {
	if err := r.scanMessage(ctx, data); err != nil {
		return err
	}
	_, domainName, err := splitAddress(rcpt)
	if err != nil {
		return err
	}
	if _, err := r.store.GetDomainByName(ctx, domainName); err != nil {
		return ErrNotLocal
	}
	return r.deliverOne(ctx, from, rcpt, data, false, false, r.isRuleSpam(ctx, data))
}

// Deliver 处理一封收到的邮件:逐个收件人投递,成功后为本地发件人保存副本。
func (r *Router) Deliver(ctx context.Context, msg *Message) error {
	return r.deliver(ctx, msg, true)
}

// DeliverWithoutSent delivers a message without creating a Sent copy. Webmail
// tracking uses it for recipient-specific bodies, then saves one clean copy
// after every recipient has been accepted.
func (r *Router) DeliverWithoutSent(ctx context.Context, msg *Message) error {
	return r.deliver(ctx, msg, false)
}

func (r *Router) deliver(ctx context.Context, msg *Message, saveSent bool) error {
	if err := r.scanMessage(ctx, msg.Data); err != nil {
		return err
	}
	// DMARC 聚合报告邮件(rua):解析入库,不投递到收件箱
	if isDMARCReport(msg.Data) {
		if err := r.saveDMARCReport(ctx, msg.Data); err != nil {
			r.logger.Warn("保存 DMARC 报告失败", "error", err)
		}
		return nil
	}
	dnsblSpam := r.isDNSBLSpam(ctx, msg.ClientIP)
	ruleSpam := r.isRuleSpam(ctx, msg.Data)
	for _, rcpt := range msg.Rcpts {
		if err := r.deliverOne(ctx, msg.From, rcpt, msg.Data, msg.Quarantine, dnsblSpam, ruleSpam); err != nil {
			return err
		}
	}
	if saveSent {
		// 发件人也是本地用户时,在发件箱留底(有 Bcc 时用 SentData 保留密送头)
		sentData := msg.Data
		if len(msg.SentData) > 0 {
			sentData = msg.SentData
		}
		r.saveToSent(ctx, msg.From, sentData)
	}
	return nil
}

// isDMARCReport 判断邮件是否为 DMARC 聚合报告(Content-Type: multipart/report; report-type=dmarc)。
func isDMARCReport(data []byte) bool {
	head := string(data)
	if i := strings.Index(head, "\r\n\r\n"); i >= 0 {
		head = head[:i]
	}
	lower := strings.ToLower(head)
	return strings.Contains(lower, "report-type=dmarc")
}

// saveDMARCReport 解析报告邮件中的 XML 附件并入库(报告邮件不投递)。
func (r *Router) saveDMARCReport(ctx context.Context, data []byte) error {
	meta, _ := mailparse.Parse(data)
	subject := ""
	if meta != nil {
		subject = meta.Subject
	}
	atts, err := mailparse.ListAttachments(data)
	if err != nil {
		return err
	}
	// 报告通常只有一个 XML(或 gz)附件,最多尝试前 3 个
	maxTry := len(atts)
	if maxTry > 3 {
		maxTry = 3
	}
	for i := 0; i < maxTry; i++ {
		_, body, err := mailparse.OpenAttachment(data, i)
		if err != nil {
			continue
		}
		content, err := io.ReadAll(io.LimitReader(body, 32<<20))
		if err != nil {
			continue
		}
		summary, err := dmarc.ParseReport(content)
		if err != nil {
			continue // 非 XML 附件(如原始邮件内嵌),继续找下一个
		}
		return r.store.SaveDMARCReport(ctx, summary.FromDomain, subject, content,
			summary.OrgName, summary.ReportID, summary.Records, summary.PassCount)
	}
	return errors.New("报告邮件中没有可解析的 XML 附件")
}

// deliverOne 投递到单个收件人。quarantine 表示 DMARC quarantine 策略命中(入 Spam)。
func (r *Router) deliverOne(ctx context.Context, from, rcpt string, data []byte, quarantine, dnsblSpam, ruleSpam bool) error {
	return r.deliverOneSeen(ctx, from, rcpt, data, quarantine, dnsblSpam, ruleSpam, map[string]bool{})
}

// deliverOneSeen 投递到单个收件人,seen 记录已展开的地址防循环
// (别名/邮件组递归时共享同一集合)。
func (r *Router) deliverOneSeen(ctx context.Context, from, rcpt string, data []byte, quarantine, dnsblSpam, ruleSpam bool, seen map[string]bool) error {
	key := strings.ToLower(rcpt)
	if seen[key] {
		return nil // 已在投递链中出现过(别名/邮件组环),跳过
	}
	if len(seen) >= maxDeliveryExpansion {
		return fmt.Errorf("投递链展开超过上限 %d", maxDeliveryExpansion)
	}
	seen[key] = true

	local, domainName, err := splitAddress(rcpt)
	if err != nil {
		return err
	}
	_ = local

	// 本地域:投递到用户邮箱、按别名转发或分发到邮件组
	if d, err := r.store.GetDomainByName(ctx, domainName); err == nil {
		if u, _, err := r.store.GetUserByEmail(ctx, rcpt); err == nil {
			folder := "inbox"
			// DMARC/DNSBL 属于连接与认证结果,不能被可伪造地址的用户白名单覆盖。
			if quarantine || dnsblSpam {
				folder = "spam"
			} else if !r.isWhitelisted(ctx, u.ID, from) && (ruleSpam || r.isBlacklisted(ctx, u.ID, from)) {
				folder = "spam"
			}
			rel, err := r.saveToInbox(ctx, d.Name, u, folder, data)
			if err != nil {
				return err
			}
			r.ApplyAutomation(ctx, d.Name, u, from, rel, data)
			return nil
		}
		// 别名:转发到目标地址(可能是本地或外域)
		if a, err := r.store.GetAliasByAddress(ctx, rcpt); err == nil {
			return r.deliverOneSeen(ctx, from, a.TargetAddress, data, quarantine, dnsblSpam, ruleSpam, seen)
		}
		// 通配别名(catch-all):域内不存在的地址收下
		if a, err := r.store.GetCatchAllAlias(ctx, domainName); err == nil {
			return r.deliverOneSeen(ctx, from, a.TargetAddress, data, quarantine, dnsblSpam, ruleSpam, seen)
		}
		// 邮件组:逐个成员投递(成员可为用户/别名/其他邮件组)
		if l, err := r.store.GetMailListByAddress(ctx, rcpt); err == nil {
			members, _ := r.store.ListListMembers(ctx, l.ID)
			if len(members) == 0 {
				return fmt.Errorf("邮件组 %s 没有成员", rcpt)
			}
			for _, m := range members {
				if err := r.deliverOneSeen(ctx, from, m.Address, data, quarantine, dnsblSpam, ruleSpam, seen); err != nil {
					r.logger.Warn("邮件组成员投递失败", "list", rcpt, "member", m.Address, "error", err)
				}
			}
			// @成员提醒:解析 X-Mawt-Mentions 头,为被 @ 的本地成员写入铃铛提醒(失败不阻断投递)
			r.notifyMentions(ctx, from, l, data)
			return nil
		}
		return fmt.Errorf("%w: %s", ErrLocalUserNotFound, rcpt)
	}

	// 外域:进入外发队列
	_, err = r.queue.Enqueue(ctx, from, rcpt, data, nil)
	return err
}

// notifyMentions 读取邮件解析出的 @成员列表,为命中且是群成员的本地用户
// 写入 @提醒并推送实时事件(铃铛展示)。提醒失败仅记日志,不阻断邮件投递。
func (r *Router) notifyMentions(ctx context.Context, from string, l *store.MailList, data []byte) {
	meta, err := mailparse.Parse(data)
	if err != nil || len(meta.Mentions) == 0 {
		return
	}
	for _, addr := range meta.Mentions {
		// 仅提醒本地用户,且必须为本群成员(防止伪造头骚扰群外用户)
		u, _, err := r.store.GetUserByEmail(ctx, addr)
		if err != nil {
			continue
		}
		ok, err := r.store.IsListMember(ctx, l.ID, addr)
		if err != nil || !ok {
			continue
		}
		if err := r.store.CreateMention(ctx, 0, l.ID, u.ID, from, meta.Subject); err != nil {
			r.logger.Warn("写入 @成员提醒失败", "list", l.Address, "to", addr, "error", err)
			continue
		}
		if r.bus != nil {
			r.bus.Publish(events.Event{Type: events.TypeMention, UserID: u.ID})
		}
	}
}

// isDNSBLSpam 查 DNS 黑名单:仅对携带外部会话 IP 的邮件(未认证 MX 收信)生效,
// 命中返回 true(投递到 Spam 文件夹)。
func (r *Router) isDNSBLSpam(ctx context.Context, clientIP net.IP) bool {
	if len(r.rbls) == 0 || clientIP == nil {
		return false
	}
	hit, rbl := antispam.LookupDNSBL(ctx, clientIP, r.rbls)
	if hit {
		r.logger.Info("DNSBL 命中,邮件转 Spam 文件夹", "ip", clientIP.String(), "rbl", rbl)
	}
	return hit
}

// isRuleSpam 使用管理端启用的 spam 分类规则匹配邮件头、发件人、主题或正文。
func (r *Router) isRuleSpam(ctx context.Context, data []byte) bool {
	fields := r.store.LoadClassificationKeywords(ctx, "spam")
	return matchesSpamFields(fields, data)
}

func matchesSpamFields(fields map[string][]string, data []byte) bool {
	if len(fields) == 0 {
		return false
	}
	meta, _ := mailparse.Parse(data)
	header := data
	if i := bytes.Index(header, []byte("\r\n\r\n")); i >= 0 {
		header = header[:i]
	} else if i := bytes.Index(header, []byte("\n\n")); i >= 0 {
		header = header[:i]
	}
	values := map[string]string{"header": string(header)}
	if meta != nil {
		values["from_address"] = meta.FromAddress
		values["subject"] = meta.Subject
		values["body"] = meta.BodyText + "\n" + meta.HTMLBody
	}
	for field, keywords := range fields {
		value := strings.ToLower(values[field])
		if value == "" {
			continue
		}
		for _, keyword := range keywords {
			keyword = strings.ToLower(strings.TrimSpace(keyword))
			if keyword != "" && strings.Contains(value, keyword) {
				return true
			}
		}
	}
	return false
}

// MatchSpamRules 供外部代收链路复用管理端 spam 分类规则。
func (r *Router) MatchSpamRules(ctx context.Context, data []byte) bool {
	return r.isRuleSpam(ctx, data)
}

// saveToInbox 投递到本地收件箱(或 Spam 文件夹)并写入索引,受容量配额约束。
// folder 为 "inbox" 或 "spam";返回存储相对路径。
func (r *Router) saveToInbox(ctx context.Context, domain string, u *domain.User, folder string, data []byte) (string, error) {
	// 配额原子预扣(与 IMAP APPEND 共用同一检查,防并发投递 TOCTOU)
	if err := r.store.TryReserveUsedBytes(ctx, u.ID, int64(len(data))); err != nil {
		return "", fmt.Errorf("收件箱容量已满(配额 %d,需 %d 字节)", u.QuotaBytes, len(data))
	}
	reserved := true
	defer func() {
		if reserved {
			_ = r.store.AdjustUsedBytes(ctx, 0, u.ID, -int64(len(data)))
		}
	}()
	// 邮件封数上限(账户级优先,0=不限)
	if u.MaxMails != nil && *u.MaxMails > 0 {
		cnt, _ := r.store.CountMailsByUser(ctx, u.ID)
		if cnt >= *u.MaxMails {
			return "", fmt.Errorf("邮件封数已达上限 %d", *u.MaxMails)
		}
	}
	var name, rel string
	var err error
	if folder == "spam" {
		// 垃圾邮件放入 Spam 目录(与 Sent 同级),索引 folder=spam
		name, err = r.storage.SaveToFolder(domain, u.LocalPart, "Spam", data)
		rel = "Spam/" + name
	} else {
		name, err = r.storage.SaveMessage(domain, u.LocalPart, data)
		rel = "new/" + name
	}
	if err != nil {
		return "", err
	}
	if err := r.indexMail(ctx, domain, u.LocalPart, folder, rel, data); err != nil {
		// 补偿:索引失败则删除已写文件并回滚配额预扣(defer 已登记),返回错误
		// 让 SMTP 回复 451 临时失败,发件方重试;否则文件占用配额但界面/IMAP 不可见。
		if delErr := r.storage.DeleteMessage(domain, u.LocalPart, rel); delErr != nil {
			r.logger.Warn("回滚已写邮件文件失败", "to", u.LocalPart+"@"+domain, "error", delErr)
		}
		r.logger.Warn("写入邮件索引失败,已回滚投递", "to", u.LocalPart+"@"+domain, "error", err)
		return "", err
	}
	reserved = false // 预扣保留为最终用量,不再重复累加
	r.logger.Info("本地投递成功",
		"to", u.LocalPart+"@"+domain, "folder", folder, "name", name, "bytes", len(data))
	if r.bus != nil {
		// 静音会话:链上已有 muted 邮件的线程不触发新邮件通知
		meta, _ := mailparse.Parse(data)
		muted := false
		if meta != nil && meta.InReplyTo != "" {
			if isMuted, mErr := r.store.IsThreadMuted(ctx, u.ID, meta.InReplyTo); mErr == nil {
				muted = isMuted
			}
		}
		if !muted {
			_ = r.store.CreateUserNotification(ctx, 0, u.ID, "mail", "新邮件", "收到新邮件", "")
			r.bus.Publish(events.Event{Type: events.TypeNewMail, UserID: u.ID})
		}
	}
	return rel, nil
}

// isBlacklisted 判定发件人是否命中用户黑名单(prefs blacklist JSON:精确地址或 @域名 后缀)。
func (r *Router) isBlacklisted(ctx context.Context, userID int64, from string) bool {
	p, err := r.store.GetUserPrefs(ctx, userID)
	if err != nil || p.Blacklist == "" {
		return false
	}
	var list []string
	if err := json.Unmarshal([]byte(p.Blacklist), &list); err != nil {
		return false
	}
	return store.MatchBlacklist(list, from)
}

// isWhitelisted 判定发件人是否命中用户白名单(prefs whitelist JSON:精确地址或 @域名 后缀)。
// 命中白名单的邮件跳过反垃圾与黑名单判定,直接进收件箱(与黑名单同规则匹配)。
func (r *Router) isWhitelisted(ctx context.Context, userID int64, from string) bool {
	p, err := r.store.GetUserPrefs(ctx, userID)
	if err != nil || p.Whitelist == "" {
		return false
	}
	var list []string
	if err := json.Unmarshal([]byte(p.Whitelist), &list); err != nil {
		return false
	}
	return store.MatchWhitelist(list, from)
}

// markAutoForwarded 在邮件头部注入 Auto-Submitted: auto-forwarded 标记,
// 使下游收件人的自动化(自动回复/自动转发)识别该邮件为自动邮件,
// 终止 A→B→A 式的转发链循环。
func markAutoForwarded(data []byte) []byte {
	marker := []byte("Auto-Submitted: auto-forwarded\r\n")
	for _, sep := range [][]byte{[]byte("\r\n\r\n"), []byte("\n\n")} {
		if idx := bytes.Index(data, sep); idx >= 0 {
			out := make([]byte, 0, len(data)+len(marker))
			out = append(out, data[:idx]...)
			out = append(out, marker...)
			out = append(out, data[idx:]...)
			return out
		}
	}
	out := make([]byte, 0, len(data)+len(marker))
	out = append(out, marker...)
	return append(out, data...)
}

// BounceLocal 把退信(NDR)投递到本地用户收件箱;非本地地址直接忽略,
// 避免退信进入外发队列形成循环。
func (r *Router) BounceLocal(ctx context.Context, to string, data []byte) error {
	_, domainName, err := splitAddress(to)
	if err != nil {
		return nil
	}
	if _, err := r.store.GetDomainByName(ctx, domainName); err != nil {
		return nil
	}
	u, _, err := r.store.GetUserByEmail(ctx, to)
	if err != nil {
		return nil
	}
	_, err = r.saveToInbox(ctx, domainName, u, "inbox", data)
	return err
}

// ApplyAutomation 在邮件落库成功后应用用户自动化:过滤规则、自动回复、自动转发。
// 本地投递与外部代收共用(装配方把本方法注入 fetch.AutomationHook);失败仅记日志,不影响主流程。
func (r *Router) ApplyAutomation(ctx context.Context, domainName string, u *domain.User, from string, rel string, data []byte) {
	prefs, err := r.store.GetUserPrefs(ctx, u.ID)
	if err != nil {
		return
	}
	filters, _ := r.store.ListFilters(ctx, u.ID, 0)
	rules, _ := r.store.ListActiveAutoRules(ctx, u.ID)
	needOrganize := prefs.OrganizeAutoFilterImportant || prefs.OrganizeAutoClassifyLabel
	if !prefs.AutoReplyEnabled && !prefs.ForwardEnabled && len(filters) == 0 && len(rules) == 0 && !needOrganize {
		return
	}

	// 系统/自动邮件不触发自动回复,避免回环
	head := string(data)
	if i := strings.Index(head, "\r\n\r\n"); i >= 0 {
		head = head[:i]
	}
	lowerHead := strings.ToLower(head)
	isAuto := strings.Contains(lowerHead, "auto-submitted:") ||
		strings.Contains(lowerHead, "precedence:") ||
		strings.HasPrefix(strings.ToLower(from), "mailer-daemon") ||
		strings.HasPrefix(strings.ToLower(from), "postmaster") ||
		from == ""

	self := u.Email(domainName)

	// 自动回复
	if prefs.AutoReplyEnabled && !isAuto {
		meta, _ := mailparse.Parse(data)
		subject := prefs.AutoReplySubject
		if subject == "" && meta != nil {
			subject = "Re: " + meta.Subject
		}
		reply := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nAuto-Submitted: auto-replied\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
			self, from, mime.QEncoding.Encode("utf-8", subject), prefs.AutoReplyBody)
		if _, err := r.queue.Enqueue(ctx, self, from, []byte(reply), nil); err != nil {
			r.logger.Warn("自动回复入队失败", "to", from, "error", err)
		}
	}

	// 自动转发(不转发自动邮件,并给转发邮件打标记头,终止转发链循环)
	if prefs.ForwardEnabled && prefs.ForwardAddress != "" && prefs.ForwardAddress != self && !isAuto {
		if _, err := r.queue.Enqueue(ctx, self, prefs.ForwardAddress, markAutoForwarded(data), nil); err != nil {
			r.logger.Warn("自动转发入队失败", "to", prefs.ForwardAddress, "error", err)
		}
	}

	// 多规则自动回复/转发:时间窗内 + 每发件人每日去重
	if len(rules) > 0 {
		now := time.Now()
		for _, rule := range rules {
			if !store.RuleActive(rule.StartAt, rule.EndAt, now) {
				continue
			}
			if rule.Kind == "reply" && isAuto {
				continue // 系统/自动邮件不回复,避免回环
			}
			claimed, cerr := r.store.ClaimAutoRuleSend(ctx, rule.ID, from)
			if cerr != nil || !claimed {
				continue
			}
			switch rule.Kind {
			case "reply":
				meta, _ := mailparse.Parse(data)
				subject := rule.Subject
				if subject == "" && meta != nil {
					subject = "Re: " + meta.Subject
				}
				reply := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nAuto-Submitted: auto-replied\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
					self, from, mime.QEncoding.Encode("utf-8", subject), rule.Body)
				if _, err := r.queue.Enqueue(ctx, self, from, []byte(reply), nil); err != nil {
					r.logger.Warn("自动规则回复入队失败", "rule", rule.ID, "error", err)
				}
			case "forward":
				if rule.Target != "" && rule.Target != self && !isAuto {
					if _, err := r.queue.Enqueue(ctx, self, rule.Target, markAutoForwarded(data), nil); err != nil {
						r.logger.Warn("自动规则转发入队失败", "rule", rule.ID, "error", err)
					}
				}
			}
		}
	}

	// 过滤规则(条件:from/subject/to/cc/bcc/size_larger;动作:read/star/trash/move/label/snooze)
	// 与整理偏好(自动筛选重要邮件/自动分类打标)共用解析结果与索引行,任一需要即进入
	if len(filters) > 0 || needOrganize {
		meta, _ := mailparse.Parse(data)
		if meta == nil {
			return
		}
		m, err := r.store.GetMailByRel(ctx, u.ID, rel)
		if err != nil {
			return
		}
		// 整理:收到新邮件时自动筛选重要邮件(仅收件箱;星标联系人或发件方高优先级 → 自动红旗)
		if prefs.OrganizeAutoFilterImportant && m.Folder == "inbox" && !m.Important &&
			autoImportantHit(meta.Priority, r.store.HasStarredContact(ctx, u.ID, meta.FromAddress)) {
			yes := true
			_ = r.store.SetMailFlags(ctx, 0, u.ID, m.ID, &yes, nil, nil)
		}
		ccAddr := meta.CcAddresses // 用解析后的地址列表,不信任原始 Cc 头文本
		for _, f := range filters {
			if !f.Active {
				continue
			}
			hay := ""
			switch f.Field {
			case "from":
				hay = meta.FromAddress
			case "subject":
				hay = meta.Subject
			case "to":
				hay = meta.ToAddresses
			case "cc":
				hay = ccAddr
			case "bcc":
				hay = "" // Bcc 头不出现在收件人副本,无法匹配
			case "size_larger":
				if n, perr := strconv.ParseInt(f.Pattern, 10, 64); perr == nil && int64(len(data)) > n {
					hay = "x" // 哨兵:命中大小条件
				}
			}
			if !strings.Contains(strings.ToLower(hay), strings.ToLower(f.Pattern)) {
				continue
			}
			switch f.Action {
			case "read":
				_ = r.store.UpdateMailFlags(ctx, 0, u.ID, m.ID, true)
			case "star":
				_ = r.store.SetMailStar(ctx, 0, u.ID, m.ID, true, m.Pinned)
			case "trash":
				if _, err := r.store.MoveMail(ctx, 0, u.ID, m.ID, "trash"); err == nil {
					if newRel, err := r.storage.MoveMessage(domainName, u.LocalPart, rel, "trash"); err == nil {
						_ = r.store.UpdateMaildirRel(ctx, 0, u.ID, m.ID, newRel)
					}
				}
			case "move":
				if f.Folder == "" {
					continue
				}
				if _, err := r.store.MoveMail(ctx, 0, u.ID, m.ID, f.Folder); err == nil {
					if newRel, err := r.storage.MoveMessage(domainName, u.LocalPart, rel, "cur"); err == nil {
						_ = r.store.UpdateMaildirRel(ctx, 0, u.ID, m.ID, newRel)
					}
				}
			case "label":
				// 整理总开关:关闭时来信不自动套用 label 规则(手动打标不受影响)
				if !prefs.OrganizeAutoClassifyLabel {
					continue
				}
				if id, perr := strconv.ParseInt(f.Value, 10, 64); perr == nil && id > 0 {
					_, _ = r.store.SetMailLabels(ctx, 0, u.ID, m.ID, []int64{id})
				}
			case "snooze":
				if mins, perr := strconv.ParseInt(f.Value, 10, 64); perr == nil && mins > 0 {
					t := time.Now().Add(time.Duration(mins) * time.Minute)
					_ = r.store.SetMailFlags(ctx, 0, u.ID, m.ID, nil, nil, &t)
				}
			}
		}
	}
}

// autoImportantHit 判定来信是否应被整理「自动筛选重要邮件」标红旗:
// 发件方标记高优先级(X-Priority 1-2 / Priority: urgent)或发件人是用户星标联系人。
func autoImportantHit(senderPriority, starredContact bool) bool {
	return senderPriority || starredContact
}

// saveToSent 为本地发件人保存已发送副本并写入索引。
func (r *Router) saveToSent(ctx context.Context, from string, data []byte) {
	_, domainName, err := splitAddress(from)
	if err != nil {
		return
	}
	if _, err := r.store.GetDomainByName(ctx, domainName); err != nil {
		return // 发件人不在本地域
	}
	u, _, err := r.store.GetUserByEmail(ctx, from)
	if err != nil {
		return
	}
	// 发件箱副本同样占用配额;超限时跳过留底,不阻塞主投递。
	// 原子预扣(与收件箱投递一致),避免并发发信绕过配额检查。
	if err := r.store.TryReserveUsedBytes(ctx, u.ID, int64(len(data))); err != nil {
		if errors.Is(err, store.ErrQuotaExceeded) {
			r.logger.Warn("发件箱容量已满,跳过留底", "from", from, "quota", u.QuotaBytes, "used", u.UsedBytes)
		} else {
			r.logger.Warn("预扣发件箱配额失败", "from", from, "error", err)
		}
		return
	}
	rel, err := r.storage.SaveToFolder(domainName, u.LocalPart, "Sent", data)
	if err != nil {
		r.logger.Warn("保存发件箱失败", "from", from, "error", err)
		_ = r.store.AdjustUsedBytes(ctx, 0, u.ID, -int64(len(data))) // 文件未写,回退预扣
		return
	}
	if err := r.indexMail(ctx, domainName, u.LocalPart, "sent", rel, data); err != nil {
		// 补偿:索引失败则删除已写文件并回滚配额,发件箱留底与收件箱投递同等待遇,
		// 不留"文件占用配额但界面/IMAP 不可见"的孤儿副本。
		if delErr := r.storage.DeleteMessage(domainName, u.LocalPart, rel); delErr != nil {
			r.logger.Warn("回滚发件箱副本文件失败", "from", from, "error", delErr)
		}
		_ = r.store.AdjustUsedBytes(ctx, 0, u.ID, -int64(len(data)))
		r.logger.Warn("写入发件索引失败,已回滚留底", "from", from, "error", err)
	}
}

// indexMail 解析邮件并写入元数据索引。
func (r *Router) indexMail(ctx context.Context, domainName, local, folder, rel string, data []byte) error {
	u, _, err := r.store.GetUserByEmail(ctx, local+"@"+domainName)
	if err != nil {
		return err
	}
	meta, err := mailparse.Parse(data)
	if err != nil {
		meta = &mailparse.Meta{Subject: "(无法解析的邮件)", Date: time.Now()}
	}
	if err := r.store.IndexMail(ctx, 0, &domain.MailIndex{
		UserID:           u.ID,
		Folder:           folder,
		MaildirRel:       rel,
		MessageID:        mailparse.MessageIDOrDefault(meta.MessageID, r.hostname),
		InReplyTo:        meta.InReplyTo,
		References:       meta.References,
		Subject:          meta.Subject,
		FromAddress:      meta.FromAddress,
		FromName:         meta.FromName,
		ToAddresses:      meta.ToAddresses,
		CcAddresses:      meta.CcAddresses,
		Date:             meta.Date,
		SizeBytes:        int64(len(data)),
		BodyText:         meta.BodyText,
		HTMLBody:         meta.HTMLBody,
		HasAttachment:    mailparse.HasAttachment(data),
		AttachmentNames:  mailparse.AttachmentNames(data),
		ReceiptRequested: meta.ReceiptRequested,
		Priority:         meta.Priority,
	}); err != nil {
		return err
	}
	// 本系统生成的已读回执到达:按 In-Reply-To 标记原邮件已收到回执
	if meta.IsReceipt && meta.InReplyTo != "" {
		_ = r.store.MarkReceiptReceivedByMessageID(ctx, 0, u.ID, meta.InReplyTo)
	}
	// 会议邀请(text/calendar METHOD:REQUEST):记录 UID 与发起人,供阅读页回复
	if ics, ok := mailparse.FindCalendarPart(data); ok {
		inv := mailparse.ParseInvite(ics)
		if inv.Method == mailparse.InviteMethodRequest && inv.UID != "" {
			organizer := inv.Organizer
			if organizer == "" {
				organizer = meta.FromAddress
			}
			// 按 Maildir 路径取回刚写入的索引行,记录邀请标识
			if mm, err := r.store.GetMailByRel(ctx, u.ID, rel); err == nil {
				_ = r.store.UpdateMailInvite(ctx, 0, u.ID, mm.ID, inv.UID, organizer)
			}
		}
	}
	return nil
}

// splitAddress 拆邮箱为 local@domain。
func splitAddress(addr string) (string, string, error) {
	at := strings.LastIndex(addr, "@")
	if at <= 0 || at == len(addr)-1 {
		return "", "", fmt.Errorf("无效的邮箱地址: %q", addr)
	}
	return addr[:at], strings.ToLower(addr[at+1:]), nil
}
