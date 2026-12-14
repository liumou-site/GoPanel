/** 绑定组选择器：在创建表单或目录绑定弹窗中快捷复用一组配置。 */
import { useEffect, useState } from "react";
import { Button, message, Select, Space, Typography } from "antd";
import { getLXCBindGroups } from "@/api/lxc_bind_group";
import type { LXCBindGroup } from "@/types/container/lxc_bind_group";
import { reportError } from "@/utils/error";

export function LXCBindGroupPicker({
  actionLabel,
  onAction,
  onManage,
  loading,
  refreshKey,
}: {
  actionLabel: string;
  onAction: (group: LXCBindGroup) => void;
  onManage?: () => void;
  loading?: boolean;
  /** 管理弹窗保存 / 删除后递增，触发重新拉取。 */
  refreshKey?: number;
}) {
  const [groups, setGroups] = useState<LXCBindGroup[]>([]);
  const [selected, setSelected] = useState<number | undefined>();
  const [fetching, setFetching] = useState(false);

  useEffect(() => {
    let alive = true;
    setFetching(true);
    getLXCBindGroups()
      .then((rows) => {
        if (!alive) return;
        setGroups(rows);
        setSelected((current) =>
          rows.some((row) => row.id === current) ? current : undefined,
        );
      })
      .catch((err) => {
        if (alive) message.error(reportError(err, "加载绑定组失败"));
      })
      .finally(() => {
        if (alive) setFetching(false);
      });
    return () => {
      alive = false;
    };
  }, [refreshKey]);

  const run = () => {
    const group = groups.find((row) => row.id === selected);
    if (!group) {
      message.warning("请先选择绑定组");
      return;
    }
    onAction(group);
  };

  return (
    <Space wrap>
      <Typography.Text type="secondary">绑定组</Typography.Text>
      <Select
        size="small"
        style={{ width: 240 }}
        placeholder={groups.length ? "选择一套绑定配置" : "暂无绑定组"}
        loading={fetching}
        value={selected}
        onChange={setSelected}
        options={groups.map((group) => ({
          value: group.id,
          label: `${group.name}（${group.binds.length} 条）`,
        }))}
        notFoundContent="可先点击“管理”新建绑定组"
      />
      <Button
        size="small"
        type="primary"
        loading={loading}
        disabled={!selected}
        onClick={run}
      >
        {actionLabel}
      </Button>
      {onManage ? (
        <Button size="small" onClick={onManage}>
          管理
        </Button>
      ) : null}
    </Space>
  );
}
