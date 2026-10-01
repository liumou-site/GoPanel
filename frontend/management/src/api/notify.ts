/** 站内消息通知 API（GET /notify/messages、GET /notify/unread、POST /notify/read） */

import { request } from "@/api/client";
import type {
  NotifyListResult,
  NotifyReadResult,
  NotifyUnreadResult,
} from "@/types/notify/response";

/** 消息列表（since 之后发布的消息，倒序；limit<=0 不限） */
export function listNotifyMessages(since = 0, limit = 0) {
  return request<NotifyListResult>({
    url: "/notify/messages",
    method: "GET",
    params: { since, limit },
  });
}

/** 未读消息数（角标轮询） */
export function getNotifyUnread() {
  return request<NotifyUnreadResult>({
    url: "/notify/unread",
    method: "GET",
  });
}

/** 标记已读（id=0 表示全部已读） */
export function markNotifyRead(id = 0) {
  return request<NotifyReadResult>({
    url: "/notify/read",
    method: "POST",
    data: { id },
  });
}
