/** 代理上游绑定选择器：单选（一个网站至多绑定一个上游组，多后端由组内节点承载） */
import { Radio, Space, Typography } from "antd";
import type { UpstreamItem } from "@/types/manager/network/response";

interface ProxyUpstreamBinderProps {
  upstreamList: UpstreamItem[]; /** 可选上游列表（必填） */
  value?: string; /** 当前绑定的上游UUID（受控，空/未定义 = 不绑定） */
  onChange?: (
    uuid: string | undefined,
  ) => void; /** 绑定变更回调（Form.Item 注入） */
}

export default function ProxyUpstreamBinder({
  upstreamList,
  value,
  onChange,
}: ProxyUpstreamBinderProps) {
  return (
    <div>
      <Radio.Group
        value={value || ""}
        onChange={(e) => onChange?.(e.target.value || undefined)}
      >
        <Space direction="vertical" size={6}>
          <Radio value="">不绑定上游（转发回退本机端口）</Radio>
          {upstreamList.map((u) => (
            <Radio key={u.uuid} value={u.uuid}>
              {u.name}
              {u.dial ? <code style={{ marginLeft: 8 }}>{u.dial}</code> : null}
            </Radio>
          ))}
        </Space>
      </Radio.Group>
      {upstreamList.length === 0 && (
        <Typography.Text
          type="secondary"
          style={{ display: "block", marginTop: 8 }}
        >
          暂无可用上游：可先在「上游管理」创建
        </Typography.Text>
      )}
    </div>
  );
}
