/**
 * 应用安装向导（两步）：
 *  第 1 步 安装参数：按 app.toml 的 options 渲染表单，点「预览编排」生成 compose
 *  第 2 步 编排文件：展示按第一步参数生成的 compose，支持编辑模式手工修改
 * 两步之间可「上一步 / 下一步」往返；两步内容均保持挂载（仅切换可见性），
 * 返回上一步时已填参数、渠道、自定义变量与编排内容全部保留。
 *
 * 第三步是**后台任务的进度窗口**：安装请求创建任务后立即返回，进度、步骤、
 * 日志都来自任务行 —— 关掉抽屉也不影响安装，随时能在「任务中心」接着看，
 * 大镜像不会再因为前端等待超时而安装失败。
 *
 * 状态与请求逻辑在 @/hooks/useInstallDrawer；本文件只做步骤编排与渲染。
 */
import {
  Alert,
  Button,
  Drawer,
  Radio,
  Space,
  Steps,
  Tag,
  Typography,
} from "antd";
import type { StoreAppItem } from "@/types/store/response";
import { useInstallDrawer } from "@/hooks/useInstallDrawer";
import { STEP_COMPOSE, STEP_PARAMS, STEP_PROGRESS } from "@/hooks/installSteps";
import TaskProgress from "@/components/TaskProgress";
import InstallBinaryStep from "./InstallBinaryStep";
import InstallComposeStep from "./InstallComposeStep";
import InstallParamsStep from "./InstallParamsStep";

/** 应用部署类型标签文案（与商店列表筛选一致） */
const INSTALL_TYPE_LABELS: Record<string, string> = {
  docker: "Docker 容器",
  binary: "二进制 + systemd",
};

export default function InstallDrawer({
  app,
  open,
  onClose,
  onInstalled,
}: {
  app: StoreAppItem | null;
  open: boolean;
  onClose: () => void;
  onInstalled: () => void;
}) {
  const drawer = useInstallDrawer(app, open, onInstalled);
  const {
    form,
    detail,
    installType,
    setInstallType,
    step,
    compose,
    setCompose,
    generated,
    binaryPlan,
    editing,
    setEditing,
    warnings,
    portConflicts,
    mounts,
    syncs,
    mountRows,
    setMountRows,
    portRows,
    setPortRows,
    permissionsConfirmed,
    setPermissionsConfirmed,
    planDatabases,
    dbInstances,
    dbLoading,
    envFile,
    envExample,
    envContent,
    vars,
    planning,
    executing,
    autoStart,
    setAutoStart,
    channel,
    setChannel,
    version,
    setVersion,
    customKeys,
    toggleCustomKey,
    extraEnvEnabled,
    setExtraEnvEnabled,
    extraEnvRows,
    setExtraEnvRows,
    advancedGroups,
    channelList,
    handlePreview,
    handleBackStep,
    handleApply,
    taskId,
    handleTaskSuccess,
    handleTaskFail,
  } = drawer;
  /** 应用声明了特殊权限但尚未确认：预览 / 安装按钮禁用（后端同样强制校验） */
  const permissionsBlocked = !!detail?.permissions && !permissionsConfirmed;
  /** 安装计划检测到端口冲突：第 2 步禁止开始安装，需返回修改宿主机端口 */
  const portConflictBlocked = portConflicts.length > 0;
  /** 本次安装的部署类型：多类型应用按向导所选，单类型取应用主类型 */
  const installTypeResolved = installType || detail?.type || "docker";
  /** 二进制应用（无编排文件，第二步展示下载与 systemd 单元计划） */
  const binary = installTypeResolved === "binary";
  /** 多类型应用：第一步展示部署类型选择（Docker 容器 / 二进制 + systemd） */
  const multiType = !!detail && (detail.types?.length ?? 0) > 1;

  return (
    <Drawer
      title={detail ? `安装 ${detail.name}` : "安装应用"}
      size={720}
      open={open}
      onClose={onClose}
      destroyOnHidden
      // 安装进行中时点遮罩不关闭：避免误触丢掉进度视图（任务本身不受影响，
      // 仍可在任务中心查看）；关闭按钮始终可用
      mask={{ closable: step !== STEP_PROGRESS }}
      extra={
        <Space>
          {step === STEP_PROGRESS ? null : step === STEP_PARAMS ? (
            <Button
              loading={planning}
              disabled={permissionsBlocked}
              title={
                permissionsBlocked
                  ? "需先阅读并勾选确认下方特殊权限"
                  : undefined
              }
              onClick={handlePreview}
            >
              {binary ? "预览安装并下一步" : "预览编排并下一步"}
            </Button>
          ) : (
            <>
              <Button onClick={handleBackStep}>上一步</Button>
              <Button
                type="primary"
                loading={executing}
                disabled={permissionsBlocked || portConflictBlocked}
                title={
                  portConflictBlocked
                    ? "检测到端口占用冲突，请返回第一步修改宿主机端口或停止占用服务"
                    : permissionsBlocked
                      ? "需先阅读并勾选确认下方特殊权限"
                      : undefined
                }
                onClick={handleApply}
              >
                开始安装
              </Button>
            </>
          )}
        </Space>
      }
    >
      {detail ? (
        <>
          {portConflictBlocked && step === STEP_COMPOSE ? (
            <Alert
              type="error"
              showIcon
              style={{ marginBottom: 16 }}
              title="检测到宿主机端口占用冲突，安装已暂停"
              description={
                <span>
                  {portConflicts.join("；")}
                  。请返回第一步修改宿主机端口，或停止占用该端口的服务后重新预览；后端任务中的端口检查仍作为最后一道防线。
                </span>
              }
            />
          ) : null}
          <Steps
            size="small"
            current={step}
            style={{ marginBottom: 16 }}
            items={
              binary
                ? [
                    { title: "配置参数", description: "填写并预览安装" },
                    { title: "确认部署", description: "下载 + systemd 注册" },
                    { title: "安装进度", description: "后台执行，实时日志" },
                  ]
                : [
                    { title: "配置参数", description: "填写并预览编排" },
                    { title: "确认编排", description: "可编辑 yml 后安装" },
                    { title: "安装进度", description: "后台执行，实时日志" },
                  ]
            }
          />
          {/* 两步均保持挂载（display 切换）：表单在第 2 步仍可取值提交，
                  返回上一步时已填内容不丢失 */}
          <div style={{ display: step === STEP_PARAMS ? undefined : "none" }}>
            {multiType ? (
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
                  value={installType}
                  onChange={(e) => setInstallType(e.target.value)}
                  optionType="button"
                  buttonStyle="solid"
                  options={(detail?.types || []).map((t) => ({
                    value: t,
                    label: (
                      <Space size={4}>
                        {INSTALL_TYPE_LABELS[t] || t}
                        <Tag
                          color={t === "binary" ? "purple" : "blue"}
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
                  该应用同时提供两种部署形态：Docker 容器（compose 编排）与
                  二进制（下载 .tar.gz + systemd
                  管理）。切换类型后第二步的部署计划会随之更新。
                </Typography.Paragraph>
              </div>
            ) : null}
            <InstallParamsStep
              appId={detail.id}
              detail={detail}
              form={form}
              channelList={channelList}
              channel={channel}
              onChannelChange={setChannel}
              version={version}
              onVersionChange={setVersion}
              installType={installType}
              autoStart={autoStart}
              onAutoStartChange={setAutoStart}
              advancedGroupCount={advancedGroups.length}
              dbInstances={dbInstances}
              dbLoading={dbLoading}
              customKeys={customKeys}
              onToggleCustom={toggleCustomKey}
              extraEnvEnabled={extraEnvEnabled}
              onExtraEnvEnabledChange={setExtraEnvEnabled}
              extraEnvRows={extraEnvRows}
              onExtraEnvRowsChange={setExtraEnvRows}
              mountRows={mountRows}
              onMountRowsChange={setMountRows}
              portRows={portRows}
              onPortRowsChange={setPortRows}
              permissions={detail.permissions}
              permissionsConfirmed={permissionsConfirmed}
              onPermissionsConfirmedChange={setPermissionsConfirmed}
            />
          </div>
          <div style={{ display: step === STEP_PROGRESS ? undefined : "none" }}>
            {taskId && (
              <TaskProgress
                taskId={taskId}
                subject="安装"
                onSuccess={handleTaskSuccess}
                onFail={handleTaskFail}
              />
            )}
          </div>
          <div style={{ display: step === STEP_COMPOSE ? undefined : "none" }}>
            {binaryPlan ? (
              <InstallBinaryStep
                binary={binaryPlan}
                warnings={warnings}
                portConflicts={portConflicts}
                envFile={envFile}
                envContent={envContent}
              />
            ) : (
              <InstallComposeStep
                generated={generated}
                value={compose}
                editing={editing}
                mounts={mounts}
                syncs={syncs}
                warnings={warnings}
                portConflicts={portConflicts}
                databases={planDatabases}
                envFile={envFile}
                envExample={envExample}
                envContent={envContent}
                vars={vars}
                saving={executing}
                onChange={setCompose}
                onEditingChange={setEditing}
                onSave={() => setEditing(false)}
                onRestore={() => {
                  setCompose(generated);
                  setEditing(false);
                }}
              />
            )}
          </div>
        </>
      ) : null}
    </Drawer>
  );
}
