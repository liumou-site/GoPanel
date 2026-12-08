import { Radio, Space, Tag, Typography } from "antd";

/** 应用部署类型标签文案（与商店列表筛选一致） */
const INSTALL_TYPE_LABELS: Record<string, string> = {
  docker: "Docker 容器",
  binary: "二进制 + systemd",
  package: "原生安装包",
};

/** 多类型应用的部署类型选择：Docker 容器 / 二进制 + systemd / 原生安装包。 */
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
                color={
                  t === "binary" ? "purple" : t === "package" ? "gold" : "blue"
                }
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
        该应用提供多种部署形态：Docker 容器（compose 编排）、二进制（下载
        .tar.gz + systemd 管理）与原生安装包（.deb / .rpm +
        包自带服务）。切换类型后第二步的部署计划会随之更新。
      </Typography.Paragraph>
    </div>
  );
}
