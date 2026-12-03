/** 镜像仓库访问 / 登录状态展示元数据。 */
export interface RegistryStatusMeta {
  color: string;
  text: string;
}

/** 网络访问状态 */
export const REGISTRY_NETWORK_STATUS_META: Record<string, RegistryStatusMeta> =
  {
    success: { color: "success", text: "可访问" },
    fail: { color: "error", text: "不可访问" },
    unknown: { color: "default", text: "未检测" },
  };

/** 登录认证状态 */
export const REGISTRY_AUTH_STATUS_META: Record<string, RegistryStatusMeta> = {
  success: { color: "success", text: "登录成功" },
  fail: { color: "error", text: "登录失败" },
  not_required: { color: "processing", text: "无需认证" },
  unknown: { color: "default", text: "未检测" },
};
