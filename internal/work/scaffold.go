package work

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/errs"
	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

// InitDirectory 在新目录或空目录中创建可直接开局的作品并返回作品 ID。
func InitDirectory(dir, title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", errs.Invalid("请填写作品名")
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if len(entries) != 0 {
		return "", errs.Conflict("目录不为空，请选择新目录或空目录：%s", dir)
	}
	if err := os.MkdirAll(filepath.Join(dir, "prompts"), fsx.DirPerm); err != nil {
		return "", err
	}
	id := "local." + ids.New()
	quoted, err := jsonx.Marshal(title)
	if err != nil {
		return "", err
	}
	manifest := fmt.Sprintf("format: 1\nengine: ^%s\nopenings:\n  - {id: default, title: 故事开场, mode: generate}\nid: %s\nversion: 0.1.0\ntitle: %s\ndescription: 在这里介绍你的作品。\n", EngineVersion, id, quoted)
	const narrator = "# 执笔指令\n\n与玩家共同讲述一个故事。描写人物、环境与行动的后果，在需要玩家决定时给出选项。\n\n在这里补充世界、人物、文风与故事的走向。\n"
	for _, file := range []struct{ name, content string }{{"work.yaml", manifest}, {"prompts/narrator.md", narrator}} {
		f, err := os.OpenFile(filepath.Join(dir, file.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, fsx.PrivateFilePerm)
		if err != nil {
			return "", err
		}
		_, err = f.WriteString(file.content)
		closeErr := f.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
	}
	return id, nil
}
