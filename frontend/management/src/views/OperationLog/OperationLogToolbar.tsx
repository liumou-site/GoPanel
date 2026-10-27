/** 操作日志筛选工具栏 */

import { Button, DatePicker, Input, Select, Space } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import dayjs from "dayjs";
import type {
  OperationLogMeta,
  OperationLogQuery,
} from "@/types/manager/settings/operation_log";

interface Props {
  meta: OperationLogMeta | null;
  loading: boolean;
  onSearch: (patch: OperationLogQuery) => void;
  onReload: () => void;
}

export default function OperationLogToolbar({
  meta,
  loading,
  onSearch,
  onReload,
}: Props) {
  return (
    <Space wrap style={{ marginBottom: 16 }}>
      <Select
        allowClear
        placeholder="事件分类"
        style={{ width: 140 }}
        options={(meta?.categories || []).map((o) => ({
          value: o.value,
          label: o.label,
        }))}
        onChange={(category) => onSearch({ category })}
      />
      <Select
        allowClear
        placeholder="动作"
        style={{ width: 150 }}
        options={(meta?.actions || []).map((o) => ({
          value: o.value,
          label: o.label,
        }))}
        onChange={(action) => onSearch({ action })}
      />
      <Input
        allowClear
        placeholder="账号"
        style={{ width: 130 }}
        onPressEnter={(e) => onSearch({ username: e.currentTarget.value })}
        onBlur={(e) => onSearch({ username: e.target.value })}
      />
      <Input
        allowClear
        placeholder="来源 IP"
        style={{ width: 150 }}
        onPressEnter={(e) => onSearch({ ip: e.currentTarget.value })}
        onBlur={(e) => onSearch({ ip: e.target.value })}
      />
      <Input
        allowClear
        placeholder="路径关键字"
        style={{ width: 180 }}
        onPressEnter={(e) => onSearch({ path: e.currentTarget.value })}
        onBlur={(e) => onSearch({ path: e.target.value })}
      />
      <Select
        allowClear
        placeholder="结果"
        style={{ width: 110 }}
        options={[
          { value: "Y", label: "成功" },
          { value: "N", label: "失败" },
        ]}
        onChange={(success) => onSearch({ success })}
      />
      <DatePicker
        placeholder="日期"
        onChange={(d) =>
          onSearch({ day: d ? dayjs(d).format("YYYY-MM-DD") : undefined })
        }
      />
      <Button icon={<ReloadOutlined />} loading={loading} onClick={onReload}>
        刷新
      </Button>
    </Space>
  );
}
