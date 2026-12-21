// termsecurity.go 宿主机终端安全码（IP 白名单之外的可选准入方式）。
//
// 定位：白名单解决「从哪些来源可以开 root Shell」，安全码解决「人在别处、
// 但确实是我本人」——两者是并列的准入通道，命中任一即可：
//
//	来源 IP 在白名单内                 → 直接放行（不需要安全码）
//	不在白名单，但安全码校验通过       → 放行（会话级，30 分钟内免重复输入，见 termgate.go）
//	不在白名单，且未设置安全码         → 拒绝（强制回到白名单，不做任何降级）
//
// 存储：KV `system.host_terminal_security`，只存加盐摘要（与堡垒机安全码同一套
// 摘要算法，但各自独立的 salt/hash 记录），**不存明文、无法找回**。
//
// 刻意不做进程内缓存：安全码可能被命令行 `-rsc` 在另一个进程里重置（直接改库），
// 缓存会让「已重置」在运行中的面板里长时间不生效，而这恰恰是逃生场景。
// 单次读库的开销相对于一次终端连接可以忽略。
package ssh

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
	"cnb.cool/liumou178/GoPanel/internal/repository/kv"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// 安全码存储位置与长度约束（沿用 gopanel_kv 表，与安全入口 / 终端白名单同域）。
const (
	terminalSecurityKVType = `system`
	terminalSecurityKVKey  = `system.host_terminal_security`
	// terminalSecurityCodeMinLen / terminalSecurityCodeMaxLen 安全码长度约束
	terminalSecurityCodeMinLen = 4
	terminalSecurityCodeMaxLen = 64
)

// 安全码相关错误（handler 据此翻译为不同状态码）。
var (
	// ErrTerminalSecurityNotSet 尚未设置安全码（此时只能走 IP 白名单）
	ErrTerminalSecurityNotSet = errors.New(`尚未设置宿主机终端安全码`)
	// ErrTerminalSecurityWrong 安全码不正确
	ErrTerminalSecurityWrong = errors.New(`宿主机终端安全码不正确`)
	// ErrTerminalSecurityInvalid 安全码格式不合法
	ErrTerminalSecurityInvalid = errors.New(`宿主机终端安全码长度需为 4-64 位`)
)

// terminalSecurityRecord 安全码落库结构。
type terminalSecurityRecord struct {
	Salt      string `json:"salt"`      // 盐（随机生成，与摘要一同落库）
	Hash      string `json:"hash"`      // 安全码摘要（不落明文）
	UpdatedAt int64  `json:"updatedAt"` // 最近更新时间（Unix 秒）
}

// loadTerminalSecurity 读取安全码配置（未配置时返回空记录，不视为错误）。
func loadTerminalSecurity() (*terminalSecurityRecord, error) {
	value, ok, err := kv.New().GetValue(terminalSecurityKVType, terminalSecurityKVKey)
	if err != nil {
		return nil, err
	}
	record := &terminalSecurityRecord{}
	if !ok || strings.Compare(strings.TrimSpace(value), ``) == 0 {
		return record, nil
	}
	if err := json.Unmarshal([]byte(value), record); err != nil {
		return nil, err
	}
	return record, nil
}

// saveTerminalSecurity 写入安全码配置。
func saveTerminalSecurity(record *terminalSecurityRecord) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return kv.New().SetValue(terminalSecurityKVType, terminalSecurityKVKey, string(raw), `json`)
}

// TerminalSecurityHasCode 是否已设置安全码。
// 读库失败按「未设置」处理：安全码只是额外通道，读不到时不能把白名单路径也拖垮。
func TerminalSecurityHasCode() bool {
	record, err := loadTerminalSecurity()
	return err == nil && record != nil && strings.Compare(record.Hash, ``) != 0
}

// TerminalSecurityState 当前安全码状态（会话维度的 verified/required 由 handler 补齐）。
func TerminalSecurityState() *sshdata.TerminalSecurityStatus {
	record, err := loadTerminalSecurity()
	state := &sshdata.TerminalSecurityStatus{}
	if err != nil || strings.Compare(record.Hash, ``) == 0 {
		return state
	}
	state.HasCode = true
	state.UpdatedAt = record.UpdatedAt
	return state
}

// VerifyTerminalSecurityCode 校验安全码：未设置返回 ErrTerminalSecurityNotSet，
// 不匹配返回 ErrTerminalSecurityWrong（常量时间比对，见 secret.VerifySecurityCode）。
func VerifyTerminalSecurityCode(code string) error {
	record, err := loadTerminalSecurity()
	if err != nil {
		return err
	}
	if strings.Compare(record.Hash, ``) == 0 {
		return ErrTerminalSecurityNotSet
	}
	if !secret.VerifySecurityCode(strings.TrimSpace(code), record.Salt, record.Hash) {
		return ErrTerminalSecurityWrong
	}
	return nil
}

// SetTerminalSecurityCode 设置（首次）或修改安全码。
//
// 已设置时必须提供正确的旧安全码——否则任何拿到登录态的人都能悄悄换掉它，
// 把「本人另一处登录」变成「谁都能进」。忘记旧码的唯一出口是命令行 `-rsc`。
func SetTerminalSecurityCode(code, oldCode string) (*sshdata.TerminalSecurityStatus, error) {
	if err := checkTerminalSecurityFormat(code); err != nil {
		return nil, err
	}
	record, err := loadTerminalSecurity()
	if err != nil {
		return nil, err
	}
	if strings.Compare(record.Hash, ``) != 0 {
		if err := VerifyTerminalSecurityCode(oldCode); err != nil {
			return nil, err
		}
	}
	return writeTerminalSecurity(code)
}

// SetTerminalSecurityCodeForced 强制重置安全码（命令行 `-rsc=<新码>` 用：
// 操作者已持有服务器权限，跳过旧码校验）。
func SetTerminalSecurityCodeForced(code string) (*sshdata.TerminalSecurityStatus, error) {
	if err := checkTerminalSecurityFormat(code); err != nil {
		return nil, err
	}
	return writeTerminalSecurity(code)
}

// ResetTerminalSecurity 清除安全码配置（命令行 `-rsc` 的「清除」语义：
// 清掉后终端回到纯 IP 白名单准入）。
func ResetTerminalSecurity() error {
	return kv.New().DeleteValue(terminalSecurityKVType, terminalSecurityKVKey)
}

// checkTerminalSecurityFormat 安全码格式校验（长度 4-64）。
func checkTerminalSecurityFormat(code string) error {
	length := len(strings.TrimSpace(code))
	if length < terminalSecurityCodeMinLen || length > terminalSecurityCodeMaxLen {
		return ErrTerminalSecurityInvalid
	}
	return nil
}

// writeTerminalSecurity 生成盐与摘要并落库（不做旧码校验，调用方负责）。
func writeTerminalSecurity(code string) (*sshdata.TerminalSecurityStatus, error) {
	salt, err := secret.GenerateSalt()
	if err != nil {
		return nil, err
	}
	hash, err := secret.HashSecurityCode(strings.TrimSpace(code), salt)
	if err != nil {
		return nil, err
	}
	next := &terminalSecurityRecord{Salt: salt, Hash: hash, UpdatedAt: time.Now().Unix()}
	if err := saveTerminalSecurity(next); err != nil {
		return nil, err
	}
	// 安全码变更后，已通过校验的会话全部失效，需重新输入
	ClearTerminalGate()
	return &sshdata.TerminalSecurityStatus{HasCode: true, UpdatedAt: next.UpdatedAt}, nil
}
