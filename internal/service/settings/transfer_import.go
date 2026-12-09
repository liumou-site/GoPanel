// transfer_import.go 配置包的解析、逐项预览与应用。
//
// 两阶段刻意分开：**预览只读**（不写库、不改系统），应用阶段先对全部选中项
// 重新校验一遍再逐项落库 —— 用户在预览里看到的结论与实际应用必须一致，
// 不能出现「预览说能导、点下去才发现值非法」。
package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// TransferParse 解析并校验配置包（不看本机差异）。raw 超出上限时直接拒绝。
func TransferParse(raw []byte) (*settingsdata.TransferDoc, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf(`配置文件为空`)
	}
	if len(raw) > settingsdata.TransferMaxBytes {
		return nil, fmt.Errorf(`配置文件过大（上限 %d 字节）`, settingsdata.TransferMaxBytes)
	}
	doc := &settingsdata.TransferDoc{}
	if err := json.Unmarshal(raw, doc); err != nil {
		return nil, fmt.Errorf(`配置文件不是合法的 JSON：%v`, err)
	}
	if !strings.EqualFold(doc.Kind, settingsdata.TransferKind) {
		return nil, fmt.Errorf(`不是本面板的配置包（kind=%q）`, doc.Kind)
	}
	if doc.Version != settingsdata.TransferVersion {
		return nil, fmt.Errorf(`配置包版本不支持（包内 %d，当前支持 %d）`,
			doc.Version, settingsdata.TransferVersion)
	}
	return doc, nil
}

// TransferPreview 逐项比对配置包与本机当前值，给出 update / same / skip 结论。
func TransferPreview(raw []byte) (*settingsdata.TransferPlan, error) {
	doc, err := TransferParse(raw)
	if err != nil {
		return nil, err
	}
	current := currentTransferSettings()
	plan := &settingsdata.TransferPlan{
		Kind:         doc.Kind,
		Version:      doc.Version,
		ExportedAt:   doc.ExportedAt,
		PanelVersion: doc.PanelVersion,
		Source:       doc.Source,
		Excluded:     doc.Excluded,
		Items:        make([]settingsdata.TransferItem, 0, len(transferItems)),
		Warnings:     []string{},
	}
	for _, item := range transferItems {
		row := settingsdata.TransferItem{
			Key:     item.key,
			Label:   item.label,
			Current: item.summary(&current),
		}
		if !item.present(&doc.Settings) {
			row.Action = settingsdata.TransferActionSkip
			row.Incoming = `（未提供）`
			row.Reason = `配置包内不含此项`
			plan.Items = append(plan.Items, row)
			continue
		}
		row.Incoming = item.summary(&doc.Settings)
		skip, verr := transferValidate(item.key, &doc.Settings)
		switch {
		case verr != nil:
			row.Action = settingsdata.TransferActionSkip
			row.Reason = `配置值不合法：` + verr.Error()
		case strings.Compare(skip, ``) != 0:
			row.Action = settingsdata.TransferActionSkip
			row.Reason = skip
		case strings.Compare(row.Incoming, row.Current) == 0:
			row.Action = settingsdata.TransferActionSame
			row.Reason = `与本机一致`
		default:
			row.Action = settingsdata.TransferActionUpdate
			row.Selected = true
			plan.Applicable = true
		}
		plan.Items = append(plan.Items, row)
	}
	plan.Warnings = append(plan.Warnings, transferDNSWarnings(&doc.Settings)...)
	return plan, nil
}

// TransferApply 应用配置包中选中的配置项；keys 为空表示应用全部可应用项。
//
// 返回的 Failed 包含「未应用」与「应用失败」两类，原因逐条可读：
// 前者是目标机条件不满足（如背景图不在本机），后者是落库或系统调用出错。
func TransferApply(raw []byte, keys []string) (*settingsdata.TransferResult, error) {
	doc, err := TransferParse(raw)
	if err != nil {
		return nil, err
	}
	wanted, err := transferKeySet(keys)
	if err != nil {
		return nil, err
	}
	result := &settingsdata.TransferResult{
		Applied:  []string{},
		Failed:   []settingsdata.TransferFailure{},
		Warnings: []string{},
	}
	for _, item := range transferItems {
		if !wanted[item.key] {
			continue
		}
		if !item.present(&doc.Settings) {
			result.Failed = append(result.Failed, transferFailure(item, `配置包内不含此项`))
			continue
		}
		if skip, verr := transferValidate(item.key, &doc.Settings); verr != nil {
			result.Failed = append(result.Failed, transferFailure(item, verr.Error()))
			continue
		} else if strings.Compare(skip, ``) != 0 {
			result.Failed = append(result.Failed, transferFailure(item, skip))
			continue
		}
		if err := transferApplyItem(item.key, &doc.Settings); err != nil {
			result.Failed = append(result.Failed, transferFailure(item, err.Error()))
			continue
		}
		result.Applied = append(result.Applied, item.key)
	}
	result.Warnings = append(result.Warnings, transferDNSWarnings(&doc.Settings)...)
	return result, nil
}

// transferKeySet 归一化要应用的配置项键；空表示全部，未知键直接报错。
func transferKeySet(keys []string) (map[string]bool, error) {
	known := make(map[string]bool, len(transferItems))
	for _, item := range transferItems {
		known[item.key] = true
	}
	out := make(map[string]bool, len(transferItems))
	if len(keys) == 0 {
		for key := range known {
			out[key] = true
		}
		return out, nil
	}
	for _, raw := range keys {
		key := strings.TrimSpace(raw)
		if strings.Compare(key, ``) == 0 {
			continue
		}
		if !known[key] {
			return nil, fmt.Errorf(`未知配置项：%s`, key)
		}
		out[key] = true
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(`未选择任何配置项`)
	}
	return out, nil
}

// transferDNSWarnings DNS 落盘会改写 resolv.conf，环境提示（如符号链接由
// systemd-resolved 托管）必须在导入前后如实告诉用户，而不是等他重启机器才发现。
func transferDNSWarnings(s *settingsdata.TransferSettings) []string {
	if s.DNS == nil || !s.DNS.Enabled {
		return nil
	}
	return append([]string{}, DnsState().Warnings...)
}

// transferFailure 组装单个失败项。
func transferFailure(item transferItem, reason string) settingsdata.TransferFailure {
	return settingsdata.TransferFailure{Key: item.key, Label: item.label, Reason: reason}
}
