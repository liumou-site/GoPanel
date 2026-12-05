/** 系统设置 — 时区卡片：当前时区 / 当前时间展示与模糊搜索切换 */
import { useEffect, useState } from "react";
import {
  AutoComplete,
  Button,
  Card,
  Descriptions,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { SaveOutlined } from "@ant-design/icons";
import type {
  SystemTimeState,
  SystemTimezoneInfo,
} from "@/types/manager/settings/system";
import { useTimezoneOptions } from "@/views/Settings/useTimezoneOptions";

interface Props {
  timezone: SystemTimezoneInfo | null;
  time: SystemTimeState | null;
  loading: boolean;
  acting: boolean;
  /** 可用时区列表（来自 /manager/settings/timezone/list） */
  timezones: string[];
  /** 保存时区（由父组件统一处理请求与刷新） */
  onSave: (timezone: string) => void;
}

export default function TimezoneCard({
  timezone,
  time,
  loading,
  acting,
  timezones,
  onSave,
}: Props) {
  const [input, setInput] = useState("");
  const [search, setSearch] = useState("");
  const options = useTimezoneOptions(timezones, search);
  const displayValue = (value?: string) => value || (loading ? "加载中…" : "-");

  useEffect(() => {
    setInput((prev) => prev || timezone?.current || "");
  }, [timezone]);

  const save = () => {
    const tz = input.trim();
    if (!tz) {
      message.warning("请选择时区（IANA 名称，如 Asia/Shanghai）");
      return;
    }
    onSave(tz);
  };

  return (
    <Card size="small" title="时区">
      <Descriptions size="small" column={2} bordered>
        <Descriptions.Item label="当前时区">
          <Typography.Text className="ssh-mono" copyable>
            {displayValue(timezone?.current)}
          </Typography.Text>
          {timezone?.current && !timezone.applied && (
            <Tag style={{ marginLeft: 6 }}>与 /etc/localtime 不一致</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="当前时间">
          {`${displayValue(time?.now)}（${displayValue(
            time?.timezone || timezone?.current,
          )}）`}
        </Descriptions.Item>
      </Descriptions>
      <Space.Compact style={{ marginTop: 12, width: "100%" }}>
        <AutoComplete
          style={{ width: "100%" }}
          placeholder="搜索时区（如 Shanghai、Tokyo、GMT）"
          value={input}
          options={options}
          onChange={(v) => {
            setInput(v);
            setSearch(v);
          }}
          onSelect={(v) => setInput(String(v))}
          onOpenChange={(open) => {
            if (open) setSearch("");
          }}
          filterOption={false}
          notFoundContent={
            timezones.length === 0 ? "时区列表加载中…" : "无匹配时区"
          }
          allowClear
        />
        <Button
          type="primary"
          icon={<SaveOutlined />}
          loading={acting}
          onClick={save}
        >
          保存
        </Button>
      </Space.Compact>
    </Card>
  );
}
