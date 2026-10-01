/**
 * 后端可达性探测
 *
 * 存在意义：后端进程未启动时，Nginx/反代会用前端 index.html 兜底返回 200，
 * 前端拿到的是 HTML 而非 JSON：既不会触发 401 跳转，也不会抛错，
 * 页面只会停在「加载中」或空白，用户无法判断是配置错还是服务没起来。
 * 这里用后端全局路由 `/healthz` 做一次轻量探测（不经过 /api，避免命中兜底页）。
 */
import axios from "axios";

/** 后端可达性探测的默认结果（探测失败时按「可用」处理） */
export interface BackendProbe {
  /** 探测结果：true=可达；false=可达性不足（网络错误 / 404 / HTML 兜底页） */
  ok: boolean;
  /** 不可达时的排查指引（可直接展示给用户） */
  hint?: string;
}

/**
 * 探测后端是否真正可达。
 * 探测失败（网络错误）返回 ok=false；返回 200 且为 JSON 才认为可达。
 */
export async function probeBackend(): Promise<BackendProbe> {
  const base = import.meta.env.BASE_URL || "/";
  const url = `${base.replace(/\/+$/, "")}/healthz`.replace(/\/+/g, "/");
  try {
    const resp = await axios.get(url, {
      timeout: 5000,
      // 后端未就绪时兜底页会返回 HTML，这里要求 JSON 以便识别
      headers: { Accept: "application/json" },
      validateStatus: () => true,
    });
    const isJson =
      typeof resp.data === "object" &&
      resp.data !== null &&
      "status" in resp.data;
    if (resp.status === 200 && isJson) {
      return { ok: true };
    }
    // 200 但非 JSON：命中前端兜底页（后端进程未启动，反代回退到 index.html）
    return { ok: false, hint: probeHint(resp.status, isJson) };
  } catch (err) {
    console.error("[GoPanel] 后端可达性探测失败", err);
    return { ok: false, hint: probeHint(0, false) };
  }
}

/** 生成可达性探测的排查指引 */
function probeHint(status: number, isJson: boolean): string {
  if (status === 200 && !isJson) {
    return "后端未返回接口数据（命中前端兜底页），通常表示后端进程未启动或已退出：请查看容器日志 docker logs <容器名>，确认数据库连接是否成功";
  }
  if (status === 404) {
    return "后端健康检查接口 /healthz 返回 404，可能是版本过旧或反向代理指向了错误的端口（后端默认 12395）";
  }
  return "无法连接到后端服务，请确认后端容器正在运行、端口映射与反向代理配置正确";
}
