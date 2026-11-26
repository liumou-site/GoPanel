/**
 * 类型总桶文件：按模块 re-export 全部类型。
 *
 * 约定（frontend-spec.md §5）：新增模块在本文件追加一行
 * `export * from "./<模块>"`，模块内自带 index.ts 桶文件。
 */
export * from "./common";
export * from "./ai";
export * from "./aiAsset";
export * from "./auth";
export * from "./bastion";
export * from "./certificate";
export * from "./dashboard";
export * from "./database";
export * from "./dns";
export * from "./container";
export * from "./file";
export * from "./firewall";
export * from "./host";
export * from "./manager";
export * from "./port";
export * from "./services";
export * from "./setup";
export * from "./ssh";
export * from "./store";
export * from "./system";
export * from "./upgrade";
