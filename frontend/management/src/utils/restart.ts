/**
 * 面板重启后的恢复跳转。
 *
 * 升级 / 回滚都以后台 exec 自身的方式重启（响应先回、进程稍后替换重启），
 * 重启期间请求会短暂失败。这里轮询公开的 `/auth/entry` 直到面板恢复，
 * 然后跳转到**安全入口登录地址**（后端在重启响应的 login_url 捎带，
 * 未启用安全入口时为空，回跳当前页）——避免管理员落在安全入口拦截页上。
 */
import { getAuthEntry } from "@/api/auth";

/** 重启响应到进程真正退出 / 重新监听的宽限时间（毫秒），期间不做恢复探测 */
const RESTART_GRACE_MS = 3000;

/** 恢复探测间隔（毫秒） */
const RESTART_POLL_MS = 1500;

/** 恢复探测总超时（毫秒）：超时后放弃等待，直接刷新当前页 */
const RESTART_TIMEOUT_MS = 180_000;

/**
 * 等待面板重启完成并跳转。
 *
 * @param loginUrl 安全入口登录地址（`/<随机路径>/login`，相对站点根；空串表示未启用安全入口）
 */
export function waitForPanelAndRedirect(loginUrl = ""): void {
  const startedAt = Date.now();
  let firstPollAt = 0;
  const timer = window.setInterval(async () => {
    if (Date.now() - startedAt < RESTART_GRACE_MS) {
      return; // 宽限期：旧进程可能还在应答，此时探测没有意义
    }
    if (firstPollAt === 0) {
      firstPollAt = Date.now();
    }
    try {
      await getAuthEntry();
      // 面板已恢复：跳安全入口登录地址（未启用则回当前页）
      window.clearInterval(timer);
      if (loginUrl) {
        window.location.replace(`${window.location.origin}/#${loginUrl}`);
      } else {
        window.location.reload();
      }
    } catch {
      // 重启期间预期失败：继续探测
    }
    if (Date.now() - startedAt > RESTART_TIMEOUT_MS) {
      // 超时兜底：直接刷新，让用户自行处理
      window.clearInterval(timer);
      window.location.reload();
    }
  }, RESTART_POLL_MS);
}
