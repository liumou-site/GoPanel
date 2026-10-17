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
import { Button, Drawer, Space, Steps } from "antd";
import type { StoreAppItem } from "@/types/store/response";
import { useInstallDrawer } from "@/hooks/useInstallDrawer";
import { STEP_COMPOSE, STEP_PARAMS, STEP_PROGRESS } from "@/hooks/installSteps";
import TaskProgress from "@/components/TaskProgress";
import InstallBinaryStep from "./InstallBinaryStep";
import InstallComposeStep from "./InstallComposeStep";
import InstallParamsStep from "./InstallParamsStep";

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
    step,
    compose,
    setCompose,
    generated,
    binaryPlan,
    editing,
    setEditing,
    warnings,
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
  /** 二进制应用（无编排文件，第二步展示下载与 systemd 单元计划） */
  const binary = !!detail && detail.type === "binary";

  return (
    <Drawer
      title={detail ? `安装 ${detail.name}` : "安装应用"}
      width={720}
      open={open}
      onClose={onClose}
      destroyOnHidden
      // 安装进行中时点遮罩不关闭：避免误触丢掉进度视图（任务本身不受影响，
      // 仍可在任务中心查看）；关闭按钮始终可用
      maskClosable={step !== STEP_PROGRESS}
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
                disabled={permissionsBlocked}
                title={
                  permissionsBlocked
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
            <InstallParamsStep
              appId={detail.id}
              detail={detail}
              form={form}
              channelList={channelList}
              channel={channel}
              onChannelChange={setChannel}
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
