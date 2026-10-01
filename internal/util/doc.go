// Package util 提供与业务无关的纯函数工具。
//
// 职责边界：
//   - 无 IO、无全局状态（分页、类型转换、校验、字符串处理等）；
//   - 不得 import 本仓库其他 internal 包；
//   - 工具按功能分文件，不设"杂项"单文件堆积业务代码。
//
// 迁移自旧 webcore library/common（阶段 2）。
package util
