/**
 * Docker 配置页的版本提示条：引擎版本 + 是否达标。
 *
 * 与 DaemonStatusAlert 的分工：那条讲「配置写了有没有生效」，这条讲
 * 「这份配置在当前引擎版本上还合不合法」—— 两者都会导致 Docker 起不来，
 * 但原因一个是「没重启」、一个是「版本对不上」，提示必须分开写。
 *
 * 只在有问题时渲染（版本过低 / 版本未知 / 有字段被版本限制），
 * 正常页面不占视线。
 */
import { Alert } from "antd";
import type { DockerDaemonStatus } from "@/types/docker/response";

export default function DaemonVersionAlert({
  status,
}: {
  status?: DockerDaemonStatus | null;
}) {
  if (!status) return null;

  const items = status.items ?? [];
  const deprecated = items.filter((it) => it.deprecated);
  const unsupported = items.filter((it) => it.applicable === false);

  // 版本过低：整页能力受限，单独一条红色提示
  if (status.version_supported === false) {
    return (
      <Alert
        type="error"
        showIcon
        style={{ marginBottom: 12 }}
        message={`Docker 版本过低：${status.engine_version || "未知"}`}
        description={
          status.version_note ||
          "当前引擎版本低于面板支持的最低版本，配置项的版本边界无法可靠判断，请先升级 Docker。"
        }
      />
    );
  }

  // 版本未知：不拦，但要说清楚「本次没做版本校验」
  if (!status.engine_version) {
    return (
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="未能获取 Docker 版本"
        description={
          status.version_note ||
          "无法读取引擎版本，本次不做配置项版本校验；保存的配置项是否被当前版本支持，需自行确认。"
        }
      />
    );
  }

  if (unsupported.length === 0 && deprecated.length === 0) return null;

  return (
    <Alert
      type={unsupported.length > 0 ? "warning" : "info"}
      showIcon
      style={{ marginBottom: 12 }}
      message={
        unsupported.length > 0
          ? `当前 Docker ${status.engine_version} 不支持其中 ${unsupported.length} 项配置`
          : `当前 Docker ${status.engine_version} 有 ${deprecated.length} 项配置已废弃`
      }
      description={
        <div>
          {unsupported.map((it) => (
            <div key={it.key}>
              {it.label || it.key}：{it.note || "当前版本不支持"}
            </div>
          ))}
          {deprecated.map((it) => (
            <div key={it.key}>
              {it.label || it.key}：{it.note || "已废弃，仍可用但不建议"}
            </div>
          ))}
        </div>
      }
    />
  );
}
