/** PostgreSQL 标签页：实例选择 + 库/用户 */
import { useMemo, useState } from "react";
import { Select, Space, Button, Tabs } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useInstances } from "./useInstances";
import PgDBs from "./PgDBs";
import PgUsers from "./PgUsers";

export default function PgTab() {
  const { options, selected, setSelected, selectedOption, loading, reload } =
    useInstances();
  /** 建库同时建用户后递增，驱动已挂载的用户列表重新加载 */
  const [usersRefresh, setUsersRefresh] = useState(0);

  const pgOptions = useMemo(
    () => options.filter((o) => o.type === "postgresql"),
    [options],
  );

  const effective = useMemo(
    () => (pgOptions.some((o) => o.uuid === selected) ? selected : undefined),
    [pgOptions, selected],
  );

  return (
    <div>
      <Space style={{ marginBottom: 12 }} wrap>
        <Select
          placeholder="选择 PostgreSQL 实例"
          style={{ width: 320 }}
          loading={loading}
          value={effective}
          onChange={setSelected}
          options={pgOptions.map((o) => ({
            value: o.uuid,
            label: `${o.name} (${o.address}:${o.port})`,
          }))}
        />
        <Button icon={<ReloadOutlined />} onClick={reload}>
          刷新实例
        </Button>
        {selectedOption && (
          <span style={{ color: "var(--text-2)" }}>
            版本 {selectedOption.version || "-"} / 来源{" "}
            {selectedOption.from === "local" ? "本机容器" : "远程"}
          </span>
        )}
      </Space>
      {effective ? (
        <Tabs
          items={[
            {
              key: "dbs",
              label: "数据库",
              children: (
                <PgDBs
                  instance={effective}
                  instanceName={selectedOption?.name ?? ""}
                  onDataChanged={() => setUsersRefresh((v) => v + 1)}
                />
              ),
            },
            {
              key: "users",
              label: "用户",
              children: (
                <PgUsers instance={effective} refreshKey={usersRefresh} />
              ),
            },
          ]}
        />
      ) : (
        <div style={{ color: "var(--text-3)", padding: 24 }}>
          请先在上方选择或新建一个 PostgreSQL 实例。
        </div>
      )}
    </div>
  );
}
