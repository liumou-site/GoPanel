// localkey.go 从面板所在机器读取本机私钥，作为堡垒机主机的登录凭据。
//
// 适用场景：运维已经在本机对目标主机做好了免密登录（本机 ~/.ssh 有私钥、
// 远端 authorized_keys 有对应公钥）。此时新增主机只需选一个私钥文件名，
// 不必再把私钥文本粘进表单。私钥读出来后与「粘贴私钥」走同一条路径加密落库。
package bastion

import (
	"errors"
	"fmt"
	"strings"

	localsshkey "cnb.cool/liumou178/GoPanel/internal/service/localsshkey"
)

// LocalKeyList 列出面板所在机器上的本机私钥（供主机表单下拉选择）。
// userName 为空时按当前进程所属用户推断，失败回退 root。
func LocalKeyList(userName string) (*localsshkey.ListResult, error) {
	return localsshkey.NewService().List(strings.TrimSpace(userName))
}

// resolveLocalKey 把「本机私钥文件名」解析为 PEM 文本，写回 in.PrivateKey。
//
//   - in.LocalKeyName 为空时不做任何处理；
//   - 目标用户未指定时沿用主机登录用户（取不到再回退面板进程用户），
//     便于「用哪个账号免密登录远端，就读哪个账号的 ~/.ssh」；
//   - 私钥带口令且表单未填口令时直接提示用户补口令（加密私钥无法离线解析）；
//   - 私钥文件不可读 / 不是私钥文件时返回可读错误。
func resolveLocalKey(in *HostInput) error {
	name := strings.TrimSpace(in.LocalKeyName)
	if strings.Compare(name, ``) == 0 {
		return nil
	}
	detail, err := localsshkey.NewService().Read(localKeyUser(in), name)
	if err != nil {
		if errors.Is(err, localsshkey.ErrNotFound) {
			return fmt.Errorf(`%w: 本机私钥 %s 不存在（请检查面板所在机器的 ~/.ssh 目录）`, ErrInvalidInput, name)
		}
		if errors.Is(err, localsshkey.ErrInvalidInput) {
			return fmt.Errorf(`%w: %v`, ErrInvalidInput, err)
		}
		return fmt.Errorf(`%w: 读取本机私钥失败: %v`, ErrInvalidInput, err)
	}
	in.PrivateKey = strings.TrimSpace(detail.PrivateKey)
	if detail.Key.Encrypted && strings.Compare(strings.TrimSpace(in.Passphrase), ``) == 0 {
		return fmt.Errorf(`%w: 本机私钥 %s 设置了口令，请填写私钥口令`, ErrCredentialMissing, name)
	}
	return nil
}

// localKeyUser 读取本机私钥时的目标用户：显式指定 > 主机登录用户 > 进程用户。
//
// 之所以回落到主机登录用户，是因为「免密」通常是同账号互信：
// 用 root 免密登录远端，本机私钥就在 root 的 ~/.ssh 下。
func localKeyUser(in *HostInput) string {
	if u := strings.TrimSpace(in.LocalKeyUser); strings.Compare(u, ``) != 0 {
		return u
	}
	return strings.TrimSpace(in.Username)
}
