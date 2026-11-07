/** MongoDB 标签页：实例选择 + 数据库 */
import { useMemo } from "react";
import { Select, Space, Button } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useInstances } from "./useInstances";
import MongoDBs from "./MongoDBs";

export default function MongoTab() {
  const { options, selected, setSelected, selectedOption, loading, reload } =
    useInstances();

  const mongoOptions = useMemo(
    () => options.filter((o) => o.type === "mongodb"),
    [options],
  );

  const effective = useMemo(
    () =>
      mongoOptions.some((o) => o.uuid === selected) ? selected : undefined,
    [mongoOptions, selected],
  );

  return (
    <div>
      <Space style={{ marginBottom: 12 }} wrap>
        <Select
          placeholder="选择 MongoDB 实例"
          style={{ width: 320 }}
          loading={loading}
          value={effective}
          onChange={setSelected}
          options={mongoOptions.map((o) => ({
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
        <MongoDBs
          instance={effective}
          instanceName={selectedOption?.name ?? ""}
        />
      ) : (
        <div style={{ color: "var(--text-3)", padding: 24 }}>
          请先在上方选择或新建一个 MongoDB 实例。
        </div>
      )}
    </div>
  );
}
