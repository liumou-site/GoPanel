/** 站内消息通知 API（/notify/messages、/notify/unread、/notify/read、/notify/:id） */

import { request } from "@/api/client";
import type {
  NotifyDeleteResult,
  NotifyListResult,
  NotifyQuery,
  NotifyReadResult,
  NotifyUnreadResult,
} from "@/types/notify/response";

/** 消息列表（分页模式：通知中心与铃铛共用；level/read 可选筛选） */
export function listNotifyMessages(query: NotifyQuery = {}) {
  return request<NotifyListResult>({
    url: "/notify/messages",
    method: "GET",
    params: query,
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

/** 删除单条消息（通知中心） */
export function deleteNotifyMessage(id: number) {
  return request<NotifyDeleteResult>({
    url: `/notify/${id}`,
    method: "DELETE",
  });
}
