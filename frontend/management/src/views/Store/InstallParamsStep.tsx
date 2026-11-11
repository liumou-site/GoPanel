/**
 * 安装向导第 1 步：应用信息、版本类型（渠道）选择与安装参数表单。
 * 表单实例由 InstallDrawer 创建并传入（规范：窗体组件不自建 form）。
 */
import {
  Alert,
  Button,
  Checkbox,
  Input,
  Radio,
  Space,
  Switch,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import type { FormInstance } from "antd";
import {
  DeleteOutlined,
  LinkOutlined,
  ShopOutlined,
  UserOutlined,
} from "@ant-design/icons";
import type { StoreAppItem } from "@/types/store/response";
import type { StoreAppPermissions, StoreChannel } from "@/types/store/options";
import type { DatabaseOption } from "@/types/database/response";
import { formatDate } from "@/utils/format";
import {
  resolveStoreChannel,
  storeArchText,
  storeChannelColor,
  storeChannelLabel,
  storeChannelRollingTag,
} from "@/utils/storeChannel";
import ChannelImagePreview from "./ChannelImagePreview";
import DynamicOptionForm, { visibleStoreOptions } from "./DynamicOptionForm";
import InstallAISection from "./InstallAISection";
import InstallDatabaseSection from "./InstallDatabaseSection";
import InstallMountSection, { type MountInputRow } from "./InstallMountSection";
import InstallPermissionNotice from "./InstallPermissionNotice";
import InstallPortSection, { type PortInputRow } from "./InstallPortSection";
import StoreRepoTags from "./StoreRepoTags";
import { normalizeExternalURL } from "./storeLinks";

interface InstallParamsStepProps {
  /** 应用 ID（渠道镜像地址预览请求用） */
  appId: number;
  /** 应用详情 */
  detail: StoreAppItem;
  /** 由页面传入的表单实例 */
  form: FormInstance;
  /** 可选版本类型（渠道） */
  channelList: StoreChannel[];
  /** 当前选中的渠道 */
  channel: string;
  /** 渠道变更回调 */
  onChannelChange: (channel: string) => void;
  /** 选定的开源版本 tag（空 = 使用商店描述版本） */
  version: string;
  /** 版本变更回调（提交计划与安装时随请求上传） */
  onVersionChange: (tag: string) => void;
  /** 是否安装后自动启动 */
  autoStart: boolean;
  /** 自动启动开关回调 */
  onAutoStartChange: (value: boolean) => void;
  /** 高级参数分组数（>0 时给出提示） */
  advancedGroupCount: number;
  /** 「数据库管理」实例下拉项（应用声明 [database] 时加载） */
  dbInstances: DatabaseOption[];
  /** 实例下拉加载中 */
  dbLoading: boolean;
  /** 勾选了「自定义」的 select 参数键 */
  customKeys: string[];
  /** 切换 select 自定义取值 */
  onToggleCustom: (key: string, enabled: boolean) => void;
  /** 自定义环境变量开关与行数据 */
  extraEnvEnabled: boolean;
  onExtraEnvEnabledChange: (enabled: boolean) => void;
  extraEnvRows: { name: string; value: string }[];
  onExtraEnvRowsChange: (rows: { name: string; value: string }[]) => void;
  /** 挂载配置行（spec 默认值回填，宿主机路径可改、可新增） */
  mountRows: MountInputRow[];
  onMountRowsChange: (rows: MountInputRow[]) => void;
  /** 端口与防火墙行（spec 默认值回填，宿主机端口可改，逐行开关防火墙） */
  portRows: PortInputRow[];
  onPortRowsChange: (rows: PortInputRow[]) => void;
  /** 应用声明的特殊权限（存在时展示风险提示并要求确认） */
  permissions?: StoreAppPermissions;
  /** 特殊权限是否已确认 */
  permissionsConfirmed: boolean;
  onPermissionsConfirmedChange: (confirmed: boolean) => void;
}

export default function InstallParamsStep({
  appId,
  detail,
  form,
  channelList,
  channel,
  onChannelChange,
  version,
  onVersionChange,
  autoStart,
  onAutoStartChange,
  advancedGroupCount,
  dbInstances,
  dbLoading,
  customKeys,
  onToggleCustom,
  extraEnvEnabled,
  onExtraEnvEnabledChange,
  extraEnvRows,
  onExtraEnvRowsChange,
  mountRows,
  onMountRowsChange,
  portRows,
  onPortRowsChange,
  permissions,
  permissionsConfirmed,
  onPermissionsConfirmedChange,
}: InstallParamsStepProps) {
  return (
    <>
      <Space size={4} wrap style={{ marginBottom: 12 }}>
        <Tag color="blue">{detail.category}</Tag>
        {detail.version ? <Tag>v{detail.version}</Tag> : null}
        {detail.author ? (
          <Tag title={detail.author_url || undefined}>
            <UserOutlined /> {detail.author}
          </Tag>
        ) : null}
        {detail.publisher ? (
          <Tag title={detail.publisher_url || undefined}>
            <ShopOutlined /> {detail.publisher}
          </Tag>
        ) : null}
        {detail.project_url ? (
          <a
            href={normalizeExternalURL(detail.project_url)}
            target="_blank"
            rel="noreferrer noopener"
            title={`打开项目地址：${normalizeExternalURL(detail.project_url)}`}
          >
            <LinkOutlined /> 项目地址
          </a>
        ) : null}
        <Typography.Text type="secondary">
          最后更新：{formatDate(detail.updated_at)}
        </Typography.Text>
      </Space>
      <Typography.Paragraph type="secondary">
        {detail.description || detail.summary}
      </Typography.Paragraph>
      <Typography.Text
        type="secondary"
        style={{ display: "block", marginBottom: 16 }}
      >
        支持架构：{storeArchText(detail)}
      </Typography.Text>
      {channelList.length > 0 ? (
        <>
          <div className="store-form-group">版本类型</div>
          <Radio.Group
            value={channel}
            onChange={(e) => onChannelChange(e.target.value)}
            style={{ marginBottom: 12 }}
          >
            {channelList.map((item) => (
              <Tooltip key={item.name} title={item.description || undefined}>
                <Radio.Button value={item.name}>
                  <Tag
                    color={storeChannelColor(item.name)}
                    style={{ marginInlineEnd: 0 }}
                  >
                    {item.label || storeChannelLabel(item.name)}
                  </Tag>
                </Radio.Button>
              </Tooltip>
            ))}
          </Radio.Group>
        </>
      ) : null}
      <StoreRepoTags
        detail={detail}
        version={version}
        onVersionChange={onVersionChange}
        rollingTag={storeChannelRollingTag(channelList, channel)}
        channelLabel={resolveStoreChannel(channelList, channel)?.label}
      />
      <ChannelImagePreview
        appId={appId}
        channel={channel}
        version={version}
        form={form}
      />
      <DynamicOptionForm
        options={visibleStoreOptions(detail)}
        form={form}
        customKeys={customKeys}
        onToggleCustom={onToggleCustom}
      />
      {detail.databases && detail.databases.length > 0 ? (
        <InstallDatabaseSection
          databases={detail.databases}
          form={form}
          instances={dbInstances}
          loading={dbLoading}
          ident={detail.ident}
        />
      ) : null}
      {detail.ai ? <InstallAISection ai={detail.ai} form={form} /> : null}
      {permissions ? (
        <InstallPermissionNotice
          permissions={permissions}
          confirmed={permissionsConfirmed}
          onConfirmedChange={onPermissionsConfirmedChange}
        />
      ) : null}
      <InstallPortSection
        rows={portRows}
        onChange={onPortRowsChange}
        form={form}
        options={detail.options || []}
      />
      <InstallMountSection rows={mountRows} onChange={onMountRowsChange} />
      <div className="store-form-group">自定义环境变量</div>
      <Checkbox
        checked={extraEnvEnabled}
        onChange={(e) => onExtraEnvEnabledChange(e.target.checked)}
      >
        <span style={{ fontSize: 12 }}>
          添加自定义环境变量（写入 .env 并注入容器，如
          <code>TZ</code>、<code>JVM_OPTS</code> 等应用未声明的变量）
        </span>
      </Checkbox>
      {extraEnvEnabled && (
        <div style={{ margin: "8px 0 4px" }}>
          {extraEnvRows.map((row, idx) => (
            <Space
              key={idx}
              style={{ display: "flex", marginBottom: 4 }}
              align="baseline"
            >
              <Input
                style={{ width: 200 }}
                placeholder="变量名，如 TZ"
                value={row.name}
                onChange={(e) => {
                  const next = [...extraEnvRows];
                  next[idx] = { ...next[idx], name: e.target.value };
                  onExtraEnvRowsChange(next);
                }}
              />
              <Input
                style={{ width: 280 }}
                placeholder="变量值"
                value={row.value}
                onChange={(e) => {
                  const next = [...extraEnvRows];
                  next[idx] = { ...next[idx], value: e.target.value };
                  onExtraEnvRowsChange(next);
                }}
              />
              <Button
                size="small"
                type="text"
                danger
                icon={<DeleteOutlined />}
                onClick={() =>
                  onExtraEnvRowsChange(extraEnvRows.filter((_, i) => i !== idx))
                }
              />
            </Space>
          ))}
          <Button
            size="small"
            onClick={() =>
              onExtraEnvRowsChange([...extraEnvRows, { name: "", value: "" }])
            }
          >
            添加变量
          </Button>
        </div>
      )}
      <Space style={{ marginTop: 8 }}>
        <span>安装后自动启动：</span>
        <Switch checked={autoStart} onChange={onAutoStartChange} />
      </Space>
      {advancedGroupCount > 0 ? (
        <Alert
          type="info"
          showIcon
          style={{ marginTop: 16 }}
          message={`该应用还声明了 ${advancedGroupCount} 组高级参数，点「预览编排并下一步」后可在编排文件中查看`}
        />
      ) : null}
    </>
  );
}
