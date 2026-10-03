/**
 * 安装向导特殊权限确认状态逻辑：
 *  应用声明了 [permissions] 时必须先勾选确认才能预览 / 安装（按钮禁用 +
 *  后端双重校验），重新打开向导时状态重置（每次安装都要重新确认）。
 */
import { useState } from "react";

export function useInstallPermissions() {
  const [permissionsConfirmed, setPermissionsConfirmed] = useState(false);
  return { permissionsConfirmed, setPermissionsConfirmed };
}
