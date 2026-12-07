/** 系统相关类型统一出口：主机指标、端口与面板运行信息按领域拆分，保持既有 import 路径兼容。 */
export type {
  DiskTempMetric,
  DiskUsage,
  GPUInfo,
  HostEnvironment,
  HostMetrics,
  HostNICMetrics,
  HostOverview,
  NICAddress,
  PercentMetric,
  TempSensorMetric,
  TempsMetric,
  UsageMetric,
} from "./host";
export type {
  PortOverview,
  PortProcess,
  PortProtocol,
  PortRecord,
  PortStats,
} from "./port";
export type { PanelRuntime } from "./panel";

/** 体检相关类型见 ./check，此处转发以保持既有引用路径可用。 */
export type {
  JournalConfig,
  SystemCheckCategory,
  SystemCheckDimension,
  SystemCheckGrade,
  SystemCheckItem,
  SystemCheckLevel,
  SystemCheckNodeKind,
  SystemCheckNodeResult,
  SystemCheckNodeSummary,
  SystemCheckReport,
  SystemCheckScore,
} from "./check";
