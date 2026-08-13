import { Inbox, Send, FileText, Trash2, ShieldAlert, Archive, MailOpen, Star, Clock, AlarmClock, Bookmark, Megaphone } from "lucide-react";

// FolderItem:key 为 API 文件夹名;virtual 为只读虚拟视图(仅供列表查询,不可作为移动目标);
// custom 为用户自定义文件夹(与 IMAP 共享登记,可重命名/删除)。
export interface FolderItem {
  key: string;
  label: string;
  icon: React.ReactNode;
  unread?: number;
  total?: number;
  virtual?: boolean;
  custom?: boolean;
}

export const folderIcons = {
  inbox: <Inbox className="size-4" />,
  sent: <Send className="size-4" />,
  drafts: <FileText className="size-4" />,
  trash: <Trash2 className="size-4" />,
  spam: <ShieldAlert className="size-4" />,
  archive: <Archive className="size-4" />,
  unread: <MailOpen className="size-4" />,
  starred: <Star className="size-4" />,
  recent: <Clock className="size-4" />,
  snoozed: <AlarmClock className="size-4" />,
  subscriptions: <Bookmark className="size-4" />,
  ads: <Megaphone className="size-4" />,
};
