package ssh

import (
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
	"cnb.cool/liumou178/GoPanel/internal/service/sshmanager"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// SSHManagerSvc 宿主机 SSH 管理服务（单例）。
// 部署形态：二进制宿主机安装，面板直接管理本机 SSH。
var SSHManagerSvc = sshmanager.NewService()

// SSHEnvironment 当前执行环境
func SSHEnvironment() *sshdata.Environment {
	return SSHManagerSvc.Environment()
}

// SSHStatus SSH 服务状态
func SSHStatus() *sshdata.Status {
	return SSHManagerSvc.Status()
}

// SSHListKeys 列出指定用户 authorized_keys 中的公钥
// （第二个返回值为目标环境中的实际文件路径，便于前端提示）
func SSHListKeys(userName string) ([]*sshdata.AuthorizedKey, string, error) {
	keys, home, err := SSHManagerSvc.ListKeys(userName)
	if err != nil {
		logger.Warn(`读取 SSH 公钥失败`, zap.String(`user`, userName), zap.Error(err))
		return nil, ``, err
	}
	return keys, home + `/.ssh/authorized_keys`, nil
}

// SSHAddKey 新增公钥
func SSHAddKey(userName, pubText string) (*sshdata.AuthorizedKey, error) {
	key, err := SSHManagerSvc.AddKey(userName, pubText)
	if err != nil {
		return nil, err
	}
	if key != nil {
		logger.Info(`新增 SSH 公钥成功`,
			zap.String(`user`, userName),
			zap.String(`type`, key.Type),
			zap.String(`fingerprint`, key.Fingerprint),
		)
	}
	return key, nil
}

// SSHToggleKey 启用/禁用公钥
func SSHToggleKey(userName, id string, disabled bool) error {
	if err := SSHManagerSvc.ToggleKey(userName, id, disabled); err != nil {
		return err
	}
	logger.Info(`更新 SSH 公钥状态成功`,
		zap.String(`user`, userName), zap.String(`id`, id), zap.Bool(`disabled`, disabled))
	return nil
}

// SSHRemoveKey 删除公钥
func SSHRemoveKey(userName, id string) error {
	if err := SSHManagerSvc.RemoveKey(userName, id); err != nil {
		return err
	}
	logger.Info(`删除 SSH 公钥成功`, zap.String(`user`, userName), zap.String(`id`, id))
	return nil
}

// SSHGenerateKey 生成密钥对
func SSHGenerateKey(kind sshdata.KeyType, bits int, comment string) (*sshdata.GeneratedKey, error) {
	key, err := SSHManagerSvc.GenerateKey(kind, bits, comment)
	if err != nil {
		return nil, err
	}
	logger.Info(`生成 SSH 密钥对成功`,
		zap.String(`type`, string(key.Type)), zap.Int(`bits`, key.Bits), zap.String(`fingerprint`, key.Fingerprint))
	return key, nil
}

// SSHListPrivateKeys 列出指定用户 ~/.ssh 下的私钥
// （第二个返回值为目标环境中的 .ssh 目录路径，便于前端提示）
func SSHListPrivateKeys(userName string) ([]*sshdata.PrivateKey, string, error) {
	list, home, err := SSHManagerSvc.ListPrivateKeys(userName)
	if err != nil {
		logger.Warn(`读取 SSH 私钥列表失败`, zap.String(`user`, userName), zap.Error(err))
		return nil, ``, err
	}
	return list, home + `/.ssh`, nil
}

// SSHCreatePrivateKeyParams 创建私钥请求参数。
type SSHCreatePrivateKeyParams struct {
	User       string          // 目标用户（默认 root）
	Name       string          // 私钥文件名（空 = 自动命名）
	Kind       sshdata.KeyType // 密钥算法类型
	Bits       int             // 密钥位数
	Comment    string          // 公钥注释
	Passphrase string          // 私钥口令（空 = 不加密）
	InstallPub bool            // 同步把公钥写入 authorized_keys
}

// SSHCreatePrivateKey 创建私钥（生成密钥对并落盘）
func SSHCreatePrivateKey(p SSHCreatePrivateKeyParams) (*sshdata.PrivateKey, *sshdata.GeneratedKey, error) {
	item, key, err := SSHManagerSvc.CreatePrivateKey(sshmanager.CreatePrivateKeyParams{
		User:       p.User,
		Name:       p.Name,
		Kind:       p.Kind,
		Bits:       p.Bits,
		Comment:    p.Comment,
		Passphrase: p.Passphrase,
		InstallPub: p.InstallPub,
	})
	if err != nil {
		return nil, nil, err
	}
	if item != nil && key != nil {
		logger.Info(`创建 SSH 私钥成功`,
			zap.String(`user`, p.User), zap.String(`name`, item.Name),
			zap.String(`type`, string(key.Type)), zap.String(`fingerprint`, key.Fingerprint),
			zap.Bool(`install_public_key`, p.InstallPub))
	}
	return item, key, nil
}

// SSHImportPrivateKeyParams 导入私钥请求参数。
type SSHImportPrivateKeyParams struct {
	User       string // 目标用户（默认 root）
	Name       string // 私钥文件名（空 = 自动命名 id_imported）
	PrivateKey string // 私钥 PEM 文本
	PublicKey  string // 可选公钥文本（未提供且私钥未加密时自动派生）
	Comment    string // 可选备注
	Passphrase string // 可选私钥口令（记录到面板托管，供详情查看 / 复制）
	InstallPub bool   // 同步把公钥写入 authorized_keys
}

// SSHImportPrivateKey 导入已有私钥（手动粘贴 / 文件上传共用）。
func SSHImportPrivateKey(p SSHImportPrivateKeyParams) (*sshdata.PrivateKey, *sshdata.GeneratedKey, error) {
	item, key, err := SSHManagerSvc.ImportPrivateKey(sshmanager.ImportPrivateKeyParams{
		User:       p.User,
		Name:       p.Name,
		PrivateKey: p.PrivateKey,
		PublicKey:  p.PublicKey,
		Comment:    p.Comment,
		Passphrase: p.Passphrase,
		InstallPub: p.InstallPub,
	})
	if err != nil {
		return nil, nil, err
	}
	if item != nil && key != nil {
		logger.Info(`导入 SSH 私钥成功`,
			zap.String(`user`, p.User), zap.String(`name`, item.Name),
			zap.Bool(`has_public_key`, strings.Compare(key.PublicKey, ``) != 0),
			zap.Bool(`install_public_key`, p.InstallPub))
	}
	return item, key, nil
}

// SSHGetPrivateKey 读取私钥详情（含 PEM 内容与托管的口令）。
// passSaved 表示口令是否已在面板托管（可复制）；未托管时 pass 为空。
func SSHGetPrivateKey(userName, name string) (*sshdata.PrivateKey, string, string, string, bool, error) {
	item, priv, pub, err := SSHManagerSvc.GetPrivateKey(userName, name)
	if err != nil {
		return nil, ``, ``, ``, false, err
	}
	pass, passSaved, perr := SSHManagerSvc.GetPrivateKeyPassphrase(userName, name)
	if perr != nil {
		logger.Warn(`读取 SSH 私钥托管口令失败`, zap.String(`user`, userName), zap.String(`name`, name), zap.Error(perr))
		pass, passSaved = ``, false
	}
	logger.Info(`读取 SSH 私钥详情`, zap.String(`user`, userName), zap.String(`name`, name))
	return item, priv, pub, pass, passSaved, nil
}

// SSHDeletePrivateKey 删除私钥
func SSHDeletePrivateKey(userName, name string) error {
	if err := SSHManagerSvc.DeletePrivateKey(userName, name); err != nil {
		return err
	}
	logger.Info(`删除 SSH 私钥成功`, zap.String(`user`, userName), zap.String(`name`, name))
	return nil
}

// SSHLoginMode 读取全局 SSH 登录方式
func SSHLoginMode() (*sshdata.GlobalLoginInfo, error) {
	return SSHManagerSvc.GetGlobalLogin()
}

// SSHSetLoginMode 设置全局 SSH 登录方式
func SSHSetLoginMode(mode sshdata.LoginMode) (string, bool, sshdata.RootLogin, error) {
	backup, rootAdjusted, rootValue, err := SSHManagerSvc.SetGlobalLogin(mode)
	if err != nil {
		return backup, rootAdjusted, rootValue, err
	}
	logger.Info(`设置全局 SSH 登录方式成功`,
		zap.String(`mode`, string(mode)),
		zap.Bool(`root_adjusted`, rootAdjusted),
		zap.String(`root_value`, string(rootValue)),
		zap.String(`backup`, backup))
	return backup, rootAdjusted, rootValue, nil
}

// SSHRootLogin 读取 root 登录权限
func SSHRootLogin() (*sshdata.RootLoginInfo, error) {
	return SSHManagerSvc.GetRootLogin()
}

// SSHSetRootLogin 设置 root 登录权限
func SSHSetRootLogin(value sshdata.RootLogin) (string, error) {
	backup, err := SSHManagerSvc.SetRootLogin(value)
	if err != nil {
		return backup, err
	}
	logger.Info(`设置 root 登录权限成功`, zap.String(`value`, string(value)), zap.String(`backup`, backup))
	return backup, nil
}

// SSHWhitelist 读取登录白名单
func SSHWhitelist() (*sshdata.Whitelist, error) {
	return SSHManagerSvc.GetWhitelist()
}

// SSHSetWhitelist 设置登录白名单
func SSHSetWhitelist(mode sshdata.WhitelistMode, entries []*sshdata.WhitelistEntry) (string, error) {
	backup, err := SSHManagerSvc.SetWhitelist(mode, entries)
	if err != nil {
		return backup, err
	}
	logger.Info(`设置 SSH 登录白名单成功`,
		zap.String(`mode`, string(mode)), zap.Int(`count`, len(entries)), zap.String(`backup`, backup))
	return backup, nil
}

// SSHLoginLogs 查询 SSH 登录日志
func SSHLoginLogs(q *sshdata.LoginQuery) (*sshdata.LoginLogResult, error) {
	return SSHManagerSvc.LoginLogs(q)
}

// SSHRestart 重载/重启 SSH 服务
func SSHRestart(action string) error {
	if err := SSHManagerSvc.Restart(action); err != nil {
		return err
	}
	logger.Info(`SSH 服务操作成功`, zap.String(`action`, action))
	return nil
}
