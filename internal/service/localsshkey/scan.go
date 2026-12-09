// scan.go 私钥目录扫描与读盘：列目录、判别私钥文件、读取原文。
package localsshkey

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// List 列出目标用户 ~/.ssh 下的私钥文件（按名称排序）。
func (s *Service) List(userName string) (*ListResult, error) {
	name, home, err := s.homeOf(userName)
	if err != nil {
		return nil, err
	}
	sshDir := filepath.Join(home, `.ssh`)
	res := &ListResult{List: []*Key{}, User: name, Home: home, SSHDir: sshDir}
	entries, err := os.ReadDir(s.resolve(sshDir))
	if err != nil {
		if os.IsNotExist(err) {
			res.Hint = `本机 ${SSHDir} 目录不存在，可先用 ssh-keygen 生成密钥，或改用粘贴私钥的方式`
			return res, nil
		}
		res.Hint = fmt.Sprintf(`读取 %s 失败: %v`, sshDir, err)
		return res, nil
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		item := s.stat(sshDir, entry.Name())
		if item == nil {
			continue
		}
		res.List = append(res.List, item)
	}
	sort.Slice(res.List, func(i, j int) bool { return res.List[i].Name < res.List[j].Name })
	res.Total = len(res.List)
	res.CanRead = true
	if res.Total == 0 {
		res.Hint = `本机 ${SSHDir} 目录下没有可用的私钥文件`
	}
	return res, nil
}

// stat 读取单个文件档案；不是私钥文件返回 nil。
func (s *Service) stat(sshDir, name string) *Key {
	if !validName(name) {
		return nil
	}
	abs := filepath.Join(sshDir, name)
	// #nosec G304 -- 路径为 ~/.ssh 下经白名单校验的文件名
	info, err := os.Stat(s.resolve(abs))
	if err != nil || info.Size() > maxFileSize {
		return nil
	}
	data, err := os.ReadFile(s.resolve(abs))
	if err != nil || !looksLikePrivateKey(data) {
		return nil
	}
	pubText := s.readPub(sshDir, name)
	keyType, fingerprint, encrypted := describe(data, pubText)
	return &Key{
		Name:        name,
		Path:        abs,
		Type:        keyType,
		Fingerprint: fingerprint,
		Comment:     pubComment(pubText),
		Encrypted:   encrypted,
		HasPub:      strings.Compare(pubText, ``) != 0,
		Size:        info.Size(),
		Updated:     info.ModTime().Unix(),
	}
}

// Read 按名称读取目标用户 ~/.ssh 下的私钥原文。
func (s *Service) Read(userName, name string) (*Detail, error) {
	_, home, err := s.homeOf(userName)
	if err != nil {
		return nil, err
	}
	keyName := strings.TrimSpace(name)
	if !validName(keyName) {
		return nil, fmt.Errorf(`%w: 非法的私钥名称 %q`, ErrInvalidInput, keyName)
	}
	sshDir := filepath.Join(home, `.ssh`)
	item := s.stat(sshDir, keyName)
	if item == nil {
		return nil, fmt.Errorf(`%w: %s`, ErrNotFound, filepath.Join(sshDir, keyName))
	}
	// #nosec G304 -- 路径为 ~/.ssh 下经白名单校验的文件名
	raw, err := os.ReadFile(s.resolve(item.Path))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf(`%w: %s`, ErrNotFound, item.Path)
		}
		return nil, fmt.Errorf(`读取私钥 %s 失败: %w`, item.Path, err)
	}
	return &Detail{Key: item, PrivateKey: string(raw), PublicKey: s.readPub(sshDir, keyName)}, nil
}

// readPub 读取同名 .pub 公钥（不存在或读取失败返回空）。
func (s *Service) readPub(sshDir, name string) string {
	// #nosec G304 -- 路径为 ~/.ssh 下经白名单校验的文件名
	data, err := os.ReadFile(s.resolve(filepath.Join(sshDir, name+`.pub`)))
	if err != nil {
		return ``
	}
	return strings.TrimSpace(string(data))
}

// looksLikePrivateKey 判断文件内容是否为私钥（按 PEM 文件头匹配）。
func looksLikePrivateKey(data []byte) bool {
	if len(data) == 0 || len(data) > maxFileSize {
		return false
	}
	head := string(data)
	if idx := strings.IndexByte(head, '\n'); idx >= 0 {
		head = head[:idx]
	}
	head = strings.TrimSpace(strings.TrimPrefix(head, "\ufeff"))
	for _, header := range privateKeyHeaders {
		if strings.HasPrefix(head, header) {
			return true
		}
	}
	return false
}

// pemType 返回私钥 PEM 块类型（非私钥内容返回空）。
func pemType(data []byte) string {
	text := string(data)
	for _, header := range privateKeyHeaders {
		if strings.Contains(text, header) {
			return strings.TrimSuffix(strings.TrimPrefix(header, `-----BEGIN `), `-----`)
		}
	}
	return ``
}

// describe 解析私钥，返回算法、指纹与是否加密。
func describe(data []byte, pubText string) (keyType, fingerprint string, encrypted bool) {
	if parsed, ok := parseKey(data, pubText); ok {
		return parsed.keyType, parsed.fingerprint, parsed.encrypted
	}
	return pemType(data), ``, false
}
