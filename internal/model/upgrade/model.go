// model.go 软件升级域的领域说明。
//
// 升级链路：检查更新 → 下载/上传升级包 → 替换二进制 → 重启面板；
// 进度通过 Progress 结构轮询给前端，随包类型（free / pro）与部署方式
// （binary / docker / manual）走不同分支。
package upgrade
