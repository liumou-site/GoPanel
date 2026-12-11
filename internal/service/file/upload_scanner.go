// upload_scanner.go 上传内容安全扫描的注入点。
//
// 文件管理域不直接 import 病毒扫描域：病毒扫描需要读文件管理的白名单根目录，
// 直接互相引用会形成循环依赖。这里只留一个函数钩子，由 server 装配时注入
// （virus.Svc.InspectUpload），未注入时上传行为与历史完全一致。
package file

import "context"

// UploadScanner 上传内容扫描钩子。
//
// abs 为「已完整落盘的临时文件」绝对路径；返回非 nil 表示内容不可接受
// （命中病毒 / 超限拒绝），调用方负责删除临时文件并把错误透传给前端。
type UploadScanner func(ctx context.Context, abs string) error

var uploadScanner UploadScanner

// SetUploadScanner 注入上传扫描钩子（启动期调用一次）。
func SetUploadScanner(fn UploadScanner) { uploadScanner = fn }
