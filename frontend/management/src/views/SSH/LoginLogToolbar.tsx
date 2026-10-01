/** SSH 登录日志筛选栏：关键字 / 结果 / 来源 / 时间范围 */

import { Button, Input, Select, Space, Typography } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import "./ssh.css";

interface LoginLogToolbarProps {
  keyword: string; /** 搜索关键字（必填） */
  success: string; /** 登录结果筛选（Y/N/空，必填） */
  source: string; /** 日志来源筛选（必填） */
  days: number | undefined; /** 时间范围天数（可选，undefined 为不限） */
  loading: boolean; /** 加载中状态（必填） */
  files: string[]; /** 已读取的日志文件名列表（必填） */
  onKeywordChange: (value: string) => void; /** 关键字变更回调（必填） */
  onSuccessChange: (value: string) => void; /** 结果筛选变更回调（必填） */
  onSourceChange: (value: string) => void; /** 来源筛选变更回调（必填） */
  onDaysChange: (
    value: number | undefined,
  ) => void; /** 时间范围变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
}

export default function LoginLogToolbar({
  keyword,
  success,
  source,
  days,
  loading,
  files,
  onKeywordChange,
  onSuccessChange,
  onSourceChange,
  onDaysChange,
  onSearch,
  onRefresh,
}: LoginLogToolbarProps) {
  return (
    <Space className="ssh-toolbar" wrap>
      <Input
        allowClear
        placeholder="账号 / IP 关键字"
        style={{ width: 220 }}
        value={keyword}
        onChange={(e) => onKeywordChange(e.target.value)}
        onPressEnter={onSearch}
        prefix={<SearchOutlined />}
      />
      <Select
        value={success}
        style={{ width: 120 }}
        onChange={onSuccessChange}
        options={[
          { value: "", label: "全部结果" },
          { value: "Y", label: "成功" },
          { value: "N", label: "失败" },
        ]}
      />
      <Select
        value={source}
        style={{ width: 140 }}
        onChange={onSourceChange}
        options={[
          { value: "", label: "全部来源" },
          { value: "secure", label: "secure" },
          { value: "auth", label: "auth.log" },
          { value: "wtmp", label: "wtmp 会话" },
        ]}
      />
      <Select
        value={days}
        style={{ width: 130 }}
        onChange={onDaysChange}
        options={[
          { value: 1, label: "最近 1 天" },
          { value: 7, label: "最近 7 天" },
          { value: 30, label: "最近 30 天" },
          { value: undefined, label: "不限时间" },
        ]}
      />
      <Button type="primary" icon={<SearchOutlined />} onClick={onSearch}>
        查询
      </Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh} loading={loading}>
        刷新
      </Button>
      {files.length > 0 && (
        <Typography.Text type="secondary" className="ssh-mono">
          已读取：{files.join(", ")}
        </Typography.Text>
      )}
    </Space>
  );
}
