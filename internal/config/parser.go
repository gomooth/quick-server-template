package config

import (
	"os"
	"path"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/gomooth/pkg/storage"
	"github.com/gomooth/utils/fsutil"
	"github.com/gomooth/xerror"
)

// ParseConfig 解析配置
func ParseConfig(content []byte) (*ProjectConfig, error) {
	var cfg ProjectConfig
	if _, err := toml.Decode(string(content), &cfg); nil != err {
		return nil, err
	}

	if err := cfg.validate(); nil != err {
		return nil, err
	}

	return &cfg, nil
}

// validate 校验配置项的合法性与唯一性约束。
func (cnf *ProjectConfig) validate() error {
	// 端口隔离模式取值校验（遍历 serverIsolation 登记表——新端口随登记自动
	// 纳入校验；先于持久化守卫：storage 禁用态也必须报非法值，守卫提前返回
	// 会让本校验静默失效——校验落位陷阱用例见 parser_test）
	for _, port := range IsolationPorts() {
		if mode, _ := ServerIsolation(cnf, port); mode != "path" && mode != "domain" {
			return xerror.Errorf("[server.%s].isolation 非法取值 %q（合法：path=目录隔离 / domain=域名隔离；缺省 admin/user=path、openapi=domain，改后需重启）", port, mode)
		}
	}

	// 持久存储未启用时跳过连接校验
	if !cnf.Data.Persistent.Enabled {
		return nil
	}

	// 数据库连接名唯一且非空
	seen := make(map[string]bool)
	for _, conn := range cnf.Data.Persistent.Connects {
		if conn.Name == "" {
			return xerror.New("database connect name is empty")
		}
		if seen[conn.Name] {
			return xerror.Errorf("database connect name duplicated: %s", conn.Name)
		}
		seen[conn.Name] = true
	}
	return nil
}

const exampleConfigFilename = "config.example.toml" // APP 配置样例文件

func GetConfigFilename(filename string) (string, error) {
	// 快速路径：显式本地路径直接返回，零副作用（不建目录、不落盘）。
	// 历史缺陷：无条件先执行 storage.Disk("config").Path() 触发 MkdirAll，
	// 纯查询也会在 CWD 下建出 storage/config。
	if len(filename) > 0 &&
		!strings.HasPrefix(filename, "https://") && !strings.HasPrefix(filename, "http://") {
		return filename, nil
	}

	cnfPath := storage.Disk("config")
	basePath, err := cnfPath.Path()
	if err != nil {
		return "", xerror.Wrap(err, "get config path failed")
	}
	exampleFilename := path.Join(basePath, exampleConfigFilename)
	localFilename := strings.ReplaceAll(exampleFilename, ".example.", ".")
	if len(filename) == 0 {
		if fsutil.Exist(localFilename) {
			return localFilename, nil
		}

		// 如果文件不存在，自动复制
		if !fsutil.Exist(exampleFilename) {
			return "", xerror.New("配置模板文件不存在")
		}

		if _, err := fsutil.Copy(exampleFilename, localFilename); nil != err {
			return "", xerror.Wrap(err, "复制配置模板失败")
		}

		return localFilename, nil
	}

	// 如果是远程连接，则从远程下载
	if err := fsutil.Download(localFilename, filename); nil != err {
		return "", xerror.Wrapf(err, "get config from remote failed, url=%s", filename)
	}
	return localFilename, nil
}

func ClearConfigExampleFile() {
	cnfPath := storage.Disk("config")
	basePath, err := cnfPath.Path()
	if err != nil {
		return
	}
	exampleFilename := path.Join(basePath, exampleConfigFilename)
	_ = os.Remove(exampleFilename)
}
