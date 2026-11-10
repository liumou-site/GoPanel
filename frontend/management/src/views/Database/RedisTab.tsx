/** Redis 标签页：实例选择 + 状态/配置/持久化 */
import { useMemo } from "react";
import { Select, Space, Button, Tabs } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useInstances } from "./useInstances";
import RedisStatus from "./RedisStatus";
import RedisConf from "./RedisConf";
import RedisPersistence from "./RedisPersistence";
import { isCacheType } from "./instanceFormShared";

export default function RedisTab() {
  const { options, selected, setSelected, selectedOption, loading, reload } =
    useInstances();

  const redisOptions = useMemo(
    () => options.filter((o) => isCacheType(o.type)),
    [options],
  );

  const effective = useMemo(
    () =>
      redisOptions.some((o) => o.uuid === selected) ? selected : undefined,
    [redisOptions, selected],
  );

  return (
    <div>
      <Space style={{ marginBottom: 12 }} wrap>
        <Select
          placeholder="选择 Redis / Valkey 实例"
          style={{ width: 320 }}
          loading={loading}
          value={effective}
          onChange={setSelected}
          options={redisOptions.map((o) => ({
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
              key: "status",
              label: "运行状态",
              children: <RedisStatus instance={effective} />,
            },
            {
              key: "conf",
              label: "运行配置",
              children: (
                <RedisConf
                  instance={effective}
                  instanceName={selectedOption?.name ?? ""}
                />
              ),
            },
            {
              key: "persistence",
              label: "持久化",
              children: <RedisPersistence instance={effective} />,
            },
          ]}
        />
      ) : (
        <div style={{ color: "var(--text-3)", padding: 24 }}>
          请先在上方选择或新建一个 Redis / Valkey 实例。
        </div>
      )}
    </div>
  );
}
