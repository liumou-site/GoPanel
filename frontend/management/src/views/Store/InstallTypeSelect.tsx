import { Radio, Space, Tag, Typography } from "antd";

/** 应用部署类型标签文案（与商店列表筛选一致） */
const INSTALL_TYPE_LABELS: Record<string, string> = {
  docker: "Docker 容器",
  binary: "二进制 + systemd",
};

/** 多类型应用的部署类型选择：Docker 容器 / 二进制 + systemd。 */
export function InstallTypeSelect({
  types,
  value,
  onChange,
}: {
  types: string[];
  value: string;
  onChange: (type: string) => void;
}) {
  return (
    <div
      style={{
        marginBottom: 16,
        padding: "10px 12px",
        borderRadius: 8,
        background: "var(--glass-bg-strong)",
      }}
    >
      <Typography.Text strong style={{ marginRight: 12 }}>
        部署类型
      </Typography.Text>
      <Radio.Group
        value={value}
        onChange={(e) => onChange(e.target.value)}
        optionType="button"
        buttonStyle="solid"
        options={types.map((t) => ({
          value: t,
          label: (
            <Space size={4}>
              {INSTALL_TYPE_LABELS[t] || t}
              <Tag
                color={t === "binary" ? "purple" : "blue"}
                style={{ marginInlineEnd: 0 }}
              >
                {t}
              </Tag>
            </Space>
          ),
        }))}
      />
      <Typography.Paragraph
        type="secondary"
        style={{ marginTop: 8, marginBottom: 0, fontSize: 12 }}
      >
        该应用同时提供两种部署形态：Docker 容器（compose 编排）与 二进制（下载
        .tar.gz + systemd 管理）。切换类型后第二步的部署计划会随之更新。
      </Typography.Paragraph>
    </div>
  );
}
