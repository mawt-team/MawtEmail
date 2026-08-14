// Package events 提供进程内发布/订阅事件总线,用于新邮件等实时通知(SSE)。
package events

import "sync"

// 事件类型。
const (
	TypeNewMail          = "new_mail"           // 用户收件箱收到新邮件
	TypeLoginAlert       = "login_alert"        // 账号短时多次登录失败(异常登录提醒)
	TypeCalendarReminder = "calendar_reminder"  // 日历事件提醒到点
	TypeTaskReminder     = "task_reminder"      // 待办任务提醒到点
	TypeMention          = "mention"            // 邮件群 @成员提醒
	TypeAnnouncement     = "announcement"       // 公告发布/更新(广播给所有在线订阅者)
)

// Event 是一条推送事件。
type Event struct {
	Type   string `json:"type"`
	UserID int64  `json:"user_id"`
	Title  string `json:"title,omitempty"` // 事件标题等附加信息(日历提醒用)
}

// Bus 是进程内事件总线,按用户 ID 维护订阅者。
type Bus struct {
	mu   sync.Mutex
	subs map[int64]map[chan Event]struct{}
}

// New 创建事件总线。
func New() *Bus {
	return &Bus{subs: make(map[int64]map[chan Event]struct{})}
}

// Subscribe 注册订阅者,返回事件 channel;用毕需 Unsubscribe。
func (b *Bus) Subscribe(userID int64) chan Event {
	ch := make(chan Event, 16)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.subs[userID] == nil {
		b.subs[userID] = make(map[chan Event]struct{})
	}
	b.subs[userID][ch] = struct{}{}
	return ch
}

// Unsubscribe 移除订阅者并关闭 channel。
func (b *Bus) Unsubscribe(userID int64, ch chan Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if m, ok := b.subs[userID]; ok {
		if _, ok := m[ch]; ok {
			delete(m, ch)
			close(ch)
		}
		if len(m) == 0 {
			delete(b.subs, userID)
		}
	}
}

// Publish 非阻塞地向指定用户的所有订阅者推送事件;channel 满时丢弃。
func (b *Bus) Publish(ev Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs[ev.UserID] {
		select {
		case ch <- ev:
		default: // 订阅者消费慢时丢弃,避免阻塞投递
		}
	}
}

// Broadcast 非阻塞地向全部在线订阅者推送事件(公告等面向全站的事件);channel 满时丢弃。
func (b *Bus) Broadcast(ev Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, chans := range b.subs {
		for ch := range chans {
			select {
			case ch <- ev:
			default: // 订阅者消费慢时丢弃,避免阻塞投递
			}
		}
	}
}
