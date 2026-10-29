/**
 * 终端水印设置面板
 *
 * 水印是前端浮层：给「对着屏幕拍照外传」留溯源线索。
 * 口径：录制文件里不含水印，别把水印当录制防泄漏手段。
 */
import { useEffect, useState } from "react";
import { message } from "antd";
import type {
  BastionWatermark,
  BastionWatermarkInput,
} from "@/types/bastion/response";
import { getWatermark, saveWatermark } from "@/api/bastionCommand";
import { reportError } from "@/utils/error";
import WatermarkForm from "./WatermarkForm";

/** 默认值：与后端 DefaultWatermark 同口径（后端读不到时前端先渲染一份） */
const defaultWatermark: BastionWatermarkInput = {
  enabled: true,
  text: "{user} · {host} · {time}",
  opacity: 12,
  font_size: 16,
  style: "diagonal",
};

export default function WatermarkPanel() {
  const [value, setValue] = useState<BastionWatermarkInput>(defaultWatermark);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    void (async () => {
      try {
        const res: BastionWatermark = await getWatermark();
        setValue({
          enabled: res.enabled,
          text: res.text,
          opacity: res.opacity,
          font_size: res.font_size,
          style: res.style,
        });
      } catch (err) {
        message.error(reportError(err, "加载水印设置失败"));
      }
    })();
  }, []);

  const submit = async (v: BastionWatermarkInput) => {
    setSaving(true);
    try {
      const res = await saveWatermark(v);
      message.success("水印设置已保存，新开终端生效");
      setValue(res);
    } catch (err) {
      message.error(reportError(err, "保存水印设置失败"));
    } finally {
      setSaving(false);
    }
  };

  return <WatermarkForm value={value} saving={saving} onSubmit={submit} />;
}
