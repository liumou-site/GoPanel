// 表单连通性检测：保存前用表单填写的信息实测 SSH 连通性，不落库、不回写状态。
package bastion

import (
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
	sshhrepo "cnb.cool/liumou178/GoPanel/internal/repository/sshhost"

	"go.uber.org/zap"
)

// BastionHostCheckInput 表单连通性检测入口。
//
//   - 表单填写了凭据：直接用表单凭据拨号；
//   - 编辑模式（ID 非零）且凭据留空：回退使用已托管凭据（调用方需先过安全码门禁），
//     地址/端口/用户名/认证方式以表单为准，便于「改完地址立即验证」。
//
// 凭据缺失 / 参数不合法返回哨兵错误；拨号失败统一包装为 offline 结果。
func BastionHostCheckInput(req *bastiondata.FormCheckRequest) (*CheckResult, error) {
	if req == nil {
		return nil, ErrInvalidInput
	}
	in := &HostInput{
		Name:         req.Name,
		Host:         req.Host,
		Port:         req.Port,
		Username:     req.Username,
		AuthType:     req.AuthType,
		Password:     req.Password,
		PrivateKey:   req.PrivateKey,
		Passphrase:   req.Passphrase,
		LocalKeyName: req.LocalKeyName,
		LocalKeyUser: req.LocalKeyUser,
	}
	normalizeInput(in)
	if err := in.Validate(); err != nil {
		return nil, err
	}
	// 选了本机私钥则先读盘，再按「表单凭据」走检测（不落库）
	if err := resolveLocalKey(in); err != nil {
		return nil, err
	}
	cred, err := credentialsForFormCheck(req, in)
	if err != nil {
		return nil, err
	}
	result, err := CheckConnectivity(cred)
	if err != nil {
		logger.Warn(`表单连通性检测失败`,
			zap.String(`host`, cred.Host), zap.Int(`port`, cred.Port), zap.Error(err))
		return &CheckResult{Status: `offline`, Message: err.Error()}, nil
	}
	logger.Info(`表单连通性检测成功`, zap.String(`host`, cred.Host), zap.Int(`port`, cred.Port))
	return result, nil
}

// credentialsForFormCheck 组装检测用凭据（表单凭据优先，编辑模式回退托管凭据）
func credentialsForFormCheck(req *bastiondata.FormCheckRequest, in *HostInput) (*Credentials, error) {
	// 表单已给出凭据（含刚从本机私钥读出的）时优先直连，不回退托管凭据
	if strings.Compare(in.Password, ``) != 0 || strings.Compare(in.PrivateKey, ``) != 0 {
		cred := formCredentials(in)
		if _, err := authMethods(cred); err != nil {
			return nil, err
		}
		return cred, nil
	}
	if strings.Compare(req.Uuid, ``) != 0 && !req.HasCredential() {
		m, err := sshhrepo.New().GetBy(&bastiondata.QueryRequest{Uuid: req.Uuid})
		if err != nil {
			if err == berrors.ErrNotFound {
				return nil, ErrNotFound
			}
			return nil, err
		}
		cred, err := DecryptHostCredentials(m)
		if err != nil {
			return nil, err
		}
		// 连接目标以表单为准，凭据沿用托管密文解密结果
		cred.Host = in.Host
		cred.Port = in.Port
		cred.Username = in.Username
		cred.AuthType = in.AuthType
		if _, err := authMethods(cred); err != nil {
			return nil, err
		}
		return cred, nil
	}
	cred := formCredentials(in)
	if _, err := authMethods(cred); err != nil {
		return nil, err
	}
	return cred, nil
}

// formCredentials 用表单填写的连接信息组装凭据
func formCredentials(in *HostInput) *Credentials {
	return &Credentials{
		AuthType:   in.AuthType,
		Username:   in.Username,
		Password:   in.Password,
		PrivateKey: in.PrivateKey,
		Passphrase: in.Passphrase,
		Host:       in.Host,
		Port:       in.Port,
	}
}
