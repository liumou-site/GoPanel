/** 登录背景 API（系统设置 → 登录背景） */

import { request } from "@/api/client";
import type { LoginBgSaveParams } from "@/types/manager/settings/request";
import type {
  LoginBgState,
  LoginBgUploadResult,
} from "@/types/manager/settings/login_bg";

/** 查询登录背景配置与已上传文件信息 */
export function getLoginBgState() {
  return request<LoginBgState>({
    url: "/manager/settings/login-bg",
    method: "GET",
  });
}

/** 保存登录背景配置（启用 / 来源 / 外链地址 / 遮罩浓度） */
export function saveLoginBg(data: LoginBgSaveParams) {
  return request<LoginBgState>({
    url: "/manager/settings/login-bg",
    method: "POST",
    data,
  });
}

/** 上传背景图（保存后立即切换来源为 upload，仍需保存配置才在登录页生效） */
export function uploadLoginBg(file: File) {
  const form = new FormData();
  form.append("file", file, file.name);
  return request<LoginBgUploadResult>({
    url: "/manager/settings/login-bg/upload",
    method: "POST",
    data: form,
    headers: { "Content-Type": "multipart/form-data" },
    // 图片最大 8MB，给足上传时间，且不做分页参数归一化
    timeout: 120000,
    requestOptions: { joinTime: false },
  });
}

/** 清除登录背景（关闭自定义背景并删除已上传图片） */
export function clearLoginBg() {
  return request<LoginBgState>({
    url: "/manager/settings/login-bg",
    method: "DELETE",
  });
}
