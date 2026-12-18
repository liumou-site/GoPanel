/** 安装向导步骤内容：参数 / 网络 / 编排 / 进度；各步保持挂载以保留已填内容。 */
import type { InstallDrawerState } from "@/hooks/useInstallDrawer";
import {
  STEP_COMPOSE,
  STEP_NETWORK,
  STEP_PARAMS,
  STEP_PROGRESS,
} from "@/hooks/installSteps";
import TaskProgress from "@/components/TaskProgress";
import InstallBinaryStep from "./InstallBinaryStep";
import InstallPackageStep from "./InstallPackageStep";
import InstallComposeStep from "./InstallComposeStep";
import InstallParamsStep from "./InstallParamsStep";
import InstallNetworkStep from "./InstallNetworkStep";
import { InstallTypeSelect } from "./InstallTypeSelect";

interface Props {
  state: InstallDrawerState;
  step: number;
  nonContainer: boolean;
  multiType: boolean;
  /** 当前安装引擎端点标识：变化时让网络步骤重新拉取 */
  networkEngineKey: string;
  /** 网络列表加载状态回传，供抽屉禁用「下一步」 */
  onNetworkLoadingChange: (loading: boolean) => void;
}

export default function InstallStepContent({
  state,
  step,
  nonContainer,
  multiType,
  networkEngineKey,
  onNetworkLoadingChange,
}: Props) {
  const {
    detail,
    form,
    installType,
    setInstallType,
    network,
    setNetwork,
    compose,
    setCompose,
    generated,
    binaryPlan,
    packagePlan,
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
    taskId,
    handleTaskSuccess,
    handleTaskFail,
  } = state;
  if (!detail) return null;

  return (
    <>
      {/* 两步均保持挂载（display 切换）：表单在第 2 步仍可取值提交，
              返回上一步时已填内容不丢失 */}
      <div style={{ display: step === STEP_PARAMS ? undefined : "none" }}>
        {multiType ? (
          <InstallTypeSelect
            types={detail.types || []}
            value={installType}
            onChange={setInstallType}
          />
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
      <div style={{ display: step === STEP_NETWORK ? undefined : "none" }}>
        {!nonContainer && (
          <InstallNetworkStep
            value={network}
            onChange={setNetwork}
            active={step === STEP_NETWORK}
            engineKey={networkEngineKey}
            onLoadingChange={onNetworkLoadingChange}
            customNetworks={detail.custom_networks}
          />
        )}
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
        {packagePlan ? (
          <InstallPackageStep
            plan={packagePlan}
            warnings={warnings}
            portConflicts={portConflicts}
          />
        ) : binaryPlan ? (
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
  );
}
