package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// PromptTemplate 定义同一任务某一版本的规则，供不同输入复用。
type PromptTemplate struct {
	PromptID          string   // 稳定的任务名，例如 summary.basic。
	Version           string   // 这套规则的版本，例如 1.0.0。
	System            string   // 固定的角色、任务和输出要求。
	UserTemplate      string   // 用 {变量名} 标出本次输入的位置。
	RequiredVariables []string // 调用方需要提供的变量名，不含花括号。
}

// RenderedPrompt 保存一次调用准备好的消息和所用模板的标识。
type RenderedPrompt struct {
	PromptID string
	Version  string
	Messages []ChatMessage
}

const summarySystem = `TASK: summarize_json
你是技术文档摘要助手。
只根据用户提供的原文生成结果，不补充原文中没有的事实。
返回严格 JSON，包含 title、summary、keywords 三个字段。
不要返回 Markdown 代码块或 JSON 之外的解释。
`

// summaryPromptV1 每次创建独立的变量名切片，避免不同调用方互相影响。
func summaryPromptV1() PromptTemplate {
	return PromptTemplate{
		PromptID:          "summary.basic",
		Version:           "1.0.0",
		System:            summarySystem,
		UserTemplate:      "请总结下面的原文：\n\n{source_text}",
		RequiredVariables: []string{"source_text"},
	}
}

// Render 校验模板和输入，为本次调用生成独立的两条消息。失败时返回零值。
func (t PromptTemplate) Render(vars map[string]string) (RenderedPrompt, error) {
	if err := t.validate(); err != nil {
		return RenderedPrompt{}, err
	}
	if err := t.validateVariables(vars); err != nil {
		return RenderedPrompt{}, err
	}
	return RenderedPrompt{
		PromptID: t.PromptID,
		Version:  t.Version,
		Messages: []ChatMessage{
			{Role: RoleSystem, Content: t.System},
			{Role: RoleUser, Content: t.fillUser(vars)},
		},
	}, nil
}

var promptSlot = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func (t PromptTemplate) validate() error {
	if strings.TrimSpace(t.PromptID) == "" || strings.TrimSpace(t.Version) == "" {
		return fmt.Errorf("prompt id and version are required")
	}
	// 移除合法占位符后，剩余花括号说明模板格式有误。
	if strings.ContainsAny(promptSlot.ReplaceAllString(t.UserTemplate, ""), "{}") {
		return fmt.Errorf("invalid prompt placeholder")
	}
	var names []string
	for _, match := range promptSlot.FindAllStringSubmatch(t.UserTemplate, -1) {
		names = append(names, match[1])
	}
	// 同一变量可以引用多次，只能声明一次。排序前复制，保留原声明顺序。
	declared := slices.Clone(t.RequiredVariables)
	slices.Sort(declared)
	slices.Sort(names)
	used := slices.Compact(names)
	if !slices.Equal(used, declared) {
		return fmt.Errorf("prompt variables: template %v, declared %v", used, declared)
	}
	return nil
}

func (t PromptTemplate) validateVariables(vars map[string]string) error {
	var missing, unexpected []string
	for _, name := range t.RequiredVariables {
		if _, ok := vars[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return fmt.Errorf("missing prompt variables: %s", strings.Join(missing, ", "))
	}
	for name := range vars {
		if !slices.Contains(t.RequiredVariables, name) {
			unexpected = append(unexpected, name)
		}
	}
	if len(unexpected) > 0 {
		slices.Sort(unexpected)
		return fmt.Errorf("unexpected prompt variables: %s", strings.Join(unexpected, ", "))
	}
	return nil
}

func (t PromptTemplate) fillUser(vars map[string]string) string {
	// 一次替换所有占位符，原文中的 {tone} 等内容不会被再次展开。
	pairs := make([]string, 0, 2*len(t.RequiredVariables))
	for _, name := range t.RequiredVariables {
		pairs = append(pairs, "{"+name+"}", vars[name])
	}
	return strings.NewReplacer(pairs...).Replace(t.UserTemplate)
}

type promptKey struct {
	id      string
	version string
}

// PromptRegistry 按任务名和版本保存模板，构造完成后只用于读取。
type PromptRegistry struct {
	templates map[promptKey]PromptTemplate
}

// NewPromptRegistry 只登记传入的模板。任一模板无效或重复时，整批登记失败。
func NewPromptRegistry(templates ...PromptTemplate) (*PromptRegistry, error) {
	table := make(map[promptKey]PromptTemplate, len(templates))
	for _, t := range templates {
		if err := t.validate(); err != nil {
			return nil, err
		}
		key := promptKey{t.PromptID, t.Version}
		if _, exists := table[key]; exists {
			return nil, fmt.Errorf("duplicate prompt id and version: %s@%s", key.id, key.version)
		}
		// 复制结构体仍会共用切片的底层数组，登记时单独复制变量名。
		t.RequiredVariables = slices.Clone(t.RequiredVariables)
		table[key] = t
	}
	return &PromptRegistry{templates: table}, nil
}

// Render 只使用指定版本，查找失败时不回退到其他版本。
func (r *PromptRegistry) Render(id, version string, vars map[string]string) (RenderedPrompt, error) {
	t, ok := r.templates[promptKey{id, version}]
	if !ok {
		return RenderedPrompt{}, fmt.Errorf("prompt not found: %s@%s", id, version)
	}
	return t.Render(vars)
}
