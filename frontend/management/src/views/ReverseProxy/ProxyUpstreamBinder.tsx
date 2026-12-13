/** 上游绑定选择器：少量上游用模糊搜索下拉；大量上游打开二级弹窗按名称搜索后选择 */
import { useEffect, useRef, useState } from "react";
import { Button, Select, Space, Tag, Typography } from "antd";
import { ApartmentOutlined } from "@ant-design/icons";
import { getUpstreamDetail } from "@/api/upstream";
import type { UpstreamItem } from "@/types/manager/network/response";
import UpstreamSelectModal from "./UpstreamSelectModal";

/** 直接下拉的上游数量上限：以内拉全量本地模糊过滤，超过走二级弹窗服务端搜索 */
export const UPSTREAM_DIRECT_LIMIT = 50;

interface ProxyUpstreamBinderProps {
  upstreamList: UpstreamItem[]; /** 已加载的上游（首页；数量 ≤ 上限时即全量，必填） */
  total: number; /** 上游总数（判断是否走弹窗搜索，必填） */
  value?: string; /** 当前绑定的上游UUID（受控；反向代理/子网站必填） */
  onChange?: (uuid: string) => void; /** 绑定变更回调（Form.Item 注入） */
}

export default function ProxyUpstreamBinder({
  upstreamList,
  total,
  value,
  onChange,
}: ProxyUpstreamBinderProps) {
  const [pickerOpen, setPickerOpen] = useState(false);
  // 弹窗模式下选中项的展示名（选中项不在已加载页时由详情接口回填）
  const [selectedName, setSelectedName] = useState("");
  const detailFetchedRef = useRef("");

  const selected = upstreamList.find((u) => u.uuid === value);
  const usePicker = total > UPSTREAM_DIRECT_LIMIT;
  const displayName = selected?.name || selectedName;
  /** 可承接流量的上游：至少一个启用节点会汇总出 dial */
  const usable = upstreamList.filter((u) => !!u.dial);

  // 弹窗模式：编辑回显的 uuid 不在已加载页时，拉详情补显示名（失败退回显示 uuid）
  useEffect(() => {
    if (
      !usePicker ||
      !value ||
      selected ||
      detailFetchedRef.current === value
    ) {
      return;
    }
    detailFetchedRef.current = value;
    getUpstreamDetail(value)
      .then((detail) => setSelectedName(detail?.name || ""))
      .catch(() => undefined);
  }, [usePicker, value, selected]);

  if (total === 0 || (!usePicker && usable.length === 0)) {
    return (
      <Typography.Text type="secondary">
        暂无可用上游：请先到「上游管理」创建上游并绑定至少一个启用节点
      </Typography.Text>
    );
  }

  // 少量上游：模糊搜索下拉（本地过滤名称与后端地址）
  if (!usePicker) {
    return (
      <Select
        style={{ maxWidth: 520, width: "100%" }}
        value={value || ""}
        onChange={(v) => onChange?.(v)}
        showSearch={{ optionFilterProp: "search" }}
        options={upstreamList.map((u) => ({
          value: u.uuid,
          disabled: !u.dial,
          label: (
            <Space size={8}>
              <span>{u.name}</span>
              {u.dial ? (
                <code>{u.dial}</code>
              ) : (
                <Typography.Text type="danger">无启用节点</Typography.Text>
              )}
            </Space>
          ),
          search: `${u.name} ${u.dial || ""}`.toLowerCase(),
        }))}
      />
    );
  }

  // 大量上游：展示当前选择 + 二级弹窗搜索选择
  const handlePicked = (uuid: string, name: string) => {
    onChange?.(uuid);
    setSelectedName(name);
    setPickerOpen(false);
  };

  return (
    <Space orientation="vertical" size={6}>
      <Space size={8} wrap>
        {value ? (
          <>
            <Tag color="blue">{displayName || value}</Tag>
            {selected?.dial ? <code>{selected.dial}</code> : null}
            <Button size="small" onClick={() => setPickerOpen(true)}>
              更换
            </Button>
          </>
        ) : (
          <Button
            icon={<ApartmentOutlined />}
            onClick={() => setPickerOpen(true)}
          >
            选择上游（共 {total} 个，支持搜索）
          </Button>
        )}
      </Space>
      {!value && (
        <Typography.Text type="secondary">
          反向代理 / 子网站必须选择上游组
        </Typography.Text>
      )}
      <UpstreamSelectModal
        open={pickerOpen}
        onClose={() => setPickerOpen(false)}
        onPicked={handlePicked}
      />
    </Space>
  );
}
