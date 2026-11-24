/**
 * 渠道镜像地址预览（安装向导第 1 步）：选定「版本类型」后原地展示本次实际拉取的
 * 完整镜像地址（含镜像源 / 仓库 / 标签）。地址由渠道声明的镜像模板渲染而来，
 * 可能引用安装参数；参数变化时防抖刷新，与「版本类型」选择实时联动。
 *
 * 渲染失败静默降级（不阻断安装向导）：失败时展示提示，仍可从第 2 步查看最终地址。
 */
import { useEffect, useState } from "react";
import { Alert, Tag, Typography } from "antd";
import type { FormInstance } from "antd";
import { Form } from "antd";
import type { StoreChannelImageView } from "@/types/store/response";
import { previewStoreChannelImage } from "@/api/store";
import { normalizeSubmitValues } from "./DynamicOptionForm";

/** 参数变化后的防抖时长（毫秒），避免逐字符输入触发请求 */
const DEBOUNCE_MS = 350;

export default function ChannelImagePreview({
  appId,
  channel,
  version,
  form,
}: {
  /** 应用 ID */
  appId: number;
  /** 当前选中的渠道 */
  channel: string;
  /** 选定的平台版本 tag（空 = 应用注册版本；参与 STORE_APP_VERSION 渲染） */
  version?: string;
  /** 安装参数表单实例（用于取当前填写值参与渲染） */
  form: FormInstance;
}) {
  const [result, setResult] = useState<StoreChannelImageView | null>(null);
  const [error, setError] = useState("");
  const values = Form.useWatch([], form);
  // 以序列化值作为请求依赖，规避对象引用变化导致的重复请求
  const watchKey = JSON.stringify(values || {});

  useEffect(() => {
    let cancelled = false;
    const timer = setTimeout(() => {
      const raw = (form.getFieldsValue(true) || {}) as Record<string, unknown>;
      previewStoreChannelImage(
        appId,
        channel,
        normalizeSubmitValues(raw),
        version || "",
      )
        .then((res) => {
          if (!cancelled) {
            setResult(res);
            setError("");
          }
        })
        .catch(() => {
          if (!cancelled)
            setError("镜像地址预览失败，可在第 2 步确认编排后再安装");
        });
    }, DEBOUNCE_MS);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [appId, channel, watchKey, version]);

  if (error) {
    return (
      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 16 }}
        title={error}
      />
    );
  }
  if (!result || !result.image) return null;

  return (
    <Alert
      type="success"
      showIcon
      style={{ marginBottom: 16 }}
      title={
        <span>
          实际拉取镜像：
          <Typography.Text code copyable>
            {result.image}
          </Typography.Text>
        </span>
      }
      description={
        <span>
          {result.unresolved.length > 0
            ? `地址尚未完整：参数 ${result.unresolved.join("、")} 未填写，填写后自动补全。`
            : "该地址已按所选「版本类型」与当前参数渲染完成，安装时写入 .env 的 CHANNEL_IMAGE。"}
          {/*
            描述把 tag 写死（未引用 ${STORE_IMAGE_TAG}）时后端按所选版本改写了地址。
            「面板替你改了镜像地址」必须让用户看见：否则地址与描述对不上会被当成 bug，
            另一个作用是提醒应用作者把描述改规范，别再依赖面板兜底。
          */}
          {result.tag_overridden ? (
            <div style={{ marginTop: 6 }}>
              <Typography.Text type="warning" style={{ fontSize: 12 }}>
                {`该应用镜像模板未引用 \${STORE_IMAGE_TAG}，已按所选版本 ${
                  result.applied_tag || version || "本次安装版本"
                } 改写上方地址；建议应用作者更新描述后同步商店。`}
              </Typography.Text>
            </div>
          ) : null}
          {result.values?.length > 0 ? (
            <div style={{ marginTop: 6 }}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                服务端实际收到的参数（据此核对上方选择是否已生效）：
              </Typography.Text>
              <div style={{ marginTop: 4 }}>
                {result.values.map((item) => (
                  <Tag key={item.key} style={{ marginBottom: 4 }}>
                    <Typography.Text style={{ fontSize: 12 }}>
                      {item.key}={item.value}
                    </Typography.Text>
                  </Tag>
                ))}
              </div>
            </div>
          ) : null}
        </span>
      }
    />
  );
}
