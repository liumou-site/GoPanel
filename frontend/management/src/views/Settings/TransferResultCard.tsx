/**
 * 系统设置 — 配置导入结果
 *
 * 如实区分「已应用」与「未应用」：未应用的项逐条给出原因
 * （值非法 / 本机缺少前置条件 / 落库失败），不做「已处理 0 项」式的含糊结论。
 */
import { Alert, Card, Space, Table, Typography } from "antd";
import type { TransferResult } from "@/types/manager/settings/transfer";

interface Props {
  /** 导入结果 */
  result: TransferResult;
}

export default function TransferResultCard({ result }: Props) {
  return (
    <Card size="small" title="导入结果">
      <Space direction="vertical" size={8} style={{ width: "100%" }}>
        <Typography.Text>
          已应用 {result.applied.length} 项
          {result.failed.length > 0 && `，${result.failed.length} 项未应用`}
        </Typography.Text>
        {result.failed.length > 0 && (
          <Table
            size="small"
            rowKey="key"
            pagination={false}
            dataSource={result.failed}
            columns={[
              { title: "配置项", dataIndex: "label", width: 140 },
              { title: "未应用原因", dataIndex: "reason" },
            ]}
          />
        )}
        {result.warnings.length > 0 && (
          <Alert
            type="warning"
            showIcon
            message="提示"
            description={
              <ul style={{ margin: 0, paddingLeft: 18 }}>
                {result.warnings.map((item) => (
                  <li key={item}>{item}</li>
                ))}
              </ul>
            }
          />
        )}
      </Space>
    </Card>
  );
}
