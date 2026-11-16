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
  value?: string; /** 当前绑定的上游UUID（受控，空/未定义 = 不绑定） */
  onChange?: (
    uuid: string | undefined,
  ) => void; /** 绑定变更回调（Form.Item 注入） */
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

  if (total === 0) {
    return (
      <Typography.Text type="secondary">
        暂无可用上游：可先在「上游管理」创建
      </Typography.Text>
    );
  }

  // 少量上游：模糊搜索下拉（本地过滤名称与后端地址）
  if (!usePicker) {
    return (
      <Select
        style={{ maxWidth: 520, width: "100%" }}
        value={value || ""}
        onChange={(v) => onChange?.(v || undefined)}
        showSearch={{ optionFilterProp: "search" }}
        options={[
          {
            value: "",
            label: "不绑定上游（转发回退本机端口）",
            search: "不绑定 none 回退本机",
          },
          ...upstreamList.map((u) => ({
            value: u.uuid,
            label: (
              <Space size={8}>
                <span>{u.name}</span>
                {u.dial ? <code>{u.dial}</code> : null}
              </Space>
            ),
            search: `${u.name} ${u.dial || ""}`.toLowerCase(),
          })),
        ]}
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
            <Button
              size="small"
              type="text"
              danger
              onClick={() => onChange?.(undefined)}
            >
              清除（回退本机端口）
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
          未绑定上游时转发回退本机端口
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
