// Package prompts はマスターとエージェントのプロンプト(Markdown のテンプレート)を持つ。
package prompts

import (
	"bytes"
	"embed"
	"text/template"
)

//go:embed master.md phases/*.md agents/*.md
var files embed.FS

// Render は name のテンプレートに vars を入れて返す。
func Render(name string, vars map[string]any) (string, error) {
	b, err := files.ReadFile(name)
	if err != nil {
		return "", err
	}
	t, err := template.New(name).Option("missingkey=error").Parse(string(b))
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := t.Execute(&out, vars); err != nil {
		return "", err
	}
	return out.String(), nil
}

// Exists は name のテンプレートがあるか。
func Exists(name string) bool {
	_, err := files.ReadFile(name)
	return err == nil
}
