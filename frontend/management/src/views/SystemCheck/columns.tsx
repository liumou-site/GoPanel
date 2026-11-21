/** 体检明细表列定义（按级别着色，问题项直接给出处理动作） */

import { Button, Space, Tag, Tooltip, Typography } from "antd";
import { SettingOutlined } from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import type { ColumnsType } from "antd/es/table";
import type {
  SystemCheckItem,
  SystemCheckLevel,
} from "@/types/system/response";
import { categoryLabel } from "./grade";

/** 级别 → 标签样式与文案 */
export const levelTag: Record<
  SystemCheckLevel,
  { color: string; text: string }
> = {
  error: { color: "red", text: "必须处理" },
  warning: { color: "orange", text: "建议处理" },
  info: { color: "blue", text: "提示" },
  ok: { color: "green", text: "正常" },
};

/** 类别 → 展示名（与评分维度共用同一份，见 grade.ts） */

/**
 * 体检明细表列定义（hooks 形态：处理动作需要 useNavigate）。
 *
 * 「去处理」为什么用 navigate 而不是 href：面板是 HashRouter，原生 href 指向
 * /manager/... 会被浏览器当作新地址整页加载，SPA 路由匹配不到，最终落到
 * 首页 —— 页内跳转必须走路由器。带 config 的项（如日志上限）渲染「去配置」
 * 打开配置弹窗一步解决，优先于页面跳转。
 *
 * @param onConfig 打开配置弹窗（传入带 config 标记的体检项）
 */
export function useCheckColumns(
  onConfig: (item: SystemCheckItem) => void,
): ColumnsType<SystemCheckItem> {
  const navigate = useNavigate();
  return [
    {
      title: "级别",
      dataIndex: "level",
      width: 92,
      render: (level: SystemCheckLevel) => (
        <Tag color={levelTag[level]?.color}>
          {levelTag[level]?.text ?? level}
        </Tag>
      ),
    },
    {
      title: "类别",
      dataIndex: "category",
      width: 110,
      render: (category: string) => categoryLabel(category),
    },
    {
      title: "体检项",
      dataIndex: "title",
      render: (title: string, record) => (
        <Space orientation="vertical" size={2}>
          <Typography.Text strong>{title}</Typography.Text>
          {record.detail ? (
            <Typography.Text type="secondary" className="check-detail">
              {record.detail}
            </Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      title: "处理动作",
      dataIndex: "advice",
      render: (advice: string, record: SystemCheckItem) => {
        // 可配置类问题（如 journald / Docker 日志上限）：体检页内弹窗一步
        // 配置并生效，比跳到别的页面再找表单更贴近「把它修好」
        const configBtn = record.config ? (
          <Button
            type="link"
            size="small"
            icon={<SettingOutlined />}
            onClick={() => onConfig(record)}
          >
            去配置
          </Button>
        ) : null;
        // 面板内有对应功能页时给一个直达入口；tool_call 为空则不渲染
        const link =
          !record.config && record.tool_call ? (
            <Tooltip title="在面板内打开对应功能页处理">
              <Button
                type="link"
                size="small"
                onClick={() => navigate(record.tool_call)}
              >
                去处理
              </Button>
            </Tooltip>
          ) : null;
        if (!advice) {
          // 没有建议也没有入口时沿用「无需处理」，避免整列空掉
          return (
            configBtn ??
            link ?? <Typography.Text type="secondary">无需处理</Typography.Text>
          );
        }
        return (
          <Space orientation="vertical" size={2}>
            <Typography.Text className="check-advice">{advice}</Typography.Text>
            {configBtn ?? link}
          </Space>
        );
      },
    },
  ];
}
