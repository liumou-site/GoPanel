package auth

import "github.com/emmansun/gmsm/sm2"

// sm2_helpers_test.go SM2 测试辅助（仅测试使用；生产路径一律走返回 error 的接口）。

// MustSM2PublicKeyHex 获取 SM2 公钥，失败即 panic。
func MustSM2PublicKeyHex() string {
	pub, err := SM2PublicKeyHex()
	if err != nil {
		panic(err)
	}
	return pub
}

// mustSM2Keypair 获取进程内 SM2 私钥，失败即 panic。
func mustSM2Keypair() *sm2.PrivateKey {
	priv, err := sm2KeypairErr()
	if err != nil {
		panic(err)
	}
	return priv
}
