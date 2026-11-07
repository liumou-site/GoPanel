/** MySQL/MariaDB 标签页：实例选择 + 库/账号/状态参数 */
import { useMemo } from "react";
import { Select, Space, Button, Tabs } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useInstances } from "./useInstances";
import MysqlDBs from "./MysqlDBs";
import MysqlUsers from "./MysqlUsers";
import MysqlStatus from "./MysqlStatus";

export default function MysqlTab() {
  const { options, selected, setSelected, selectedOption, loading, reload } =
    useInstances();

  const mysqlOptions = useMemo(
    () => options.filter((o) => o.type === "mysql" || o.type === "mariadb"),
    [options],
  );

  const effective = useMemo(
    () =>
      mysqlOptions.some((o) => o.uuid === selected) ? selected : undefined,
    [mysqlOptions, selected],
  );

  return (
    <div>
      <Space style={{ marginBottom: 12 }} wrap>
        <Select
          placeholder="选择 MySQL/MariaDB 实例"
          style={{ width: 320 }}
          loading={loading}
          value={effective}
          onChange={setSelected}
          options={mysqlOptions.map((o) => ({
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
                <MysqlDBs
                  instance={effective}
                  instanceName={selectedOption?.name ?? ""}
                />
              ),
            },
            {
              key: "users",
              label: "账号",
              children: <MysqlUsers instance={effective} />,
            },
            {
              key: "status",
              label: "状态与参数",
              children: <MysqlStatus instance={effective} />,
            },
          ]}
        />
      ) : (
        <div style={{ color: "var(--text-3)", padding: 24 }}>
          请先在上方选择或新建一个 MySQL/MariaDB 实例。
        </div>
      )}
    </div>
  );
}
