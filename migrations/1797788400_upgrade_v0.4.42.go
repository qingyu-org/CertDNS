package migrations

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

const builtinNotifyTemplateSettingsName = "notifyTemplate"

type builtinNotifyTemplate struct {
	Name    string `json:"name"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

func builtinNotifyTemplates() []builtinNotifyTemplate {
	return []builtinNotifyTemplate{
		{
			Name:    "申请证书失败",
			Subject: "[CertDNS] 证书申请失败：{{ $workflow.name }}",
			Message: `## 证书申请失败

- **工作流**：{{ $workflow.name }}（ID：{{ $workflow.id }}）
- **运行 ID**：{{ $run.id }}
- **失败节点**：{{ $error.nodeName }}（ID：{{ $error.nodeId }}）
- **发生时间**：{{ $now }}

### 错误信息

{{ $error.message }}

请前往 CertDNS 的工作流运行记录查看完整日志，排查后重新运行。`,
		},
		{
			Name:    "部署证书失败",
			Subject: "[CertDNS] 证书部署失败：{{ $workflow.name }}",
			Message: `## 证书部署失败

- **工作流**：{{ $workflow.name }}（ID：{{ $workflow.id }}）
- **运行 ID**：{{ $run.id }}
- **失败节点**：{{ $error.nodeName }}（ID：{{ $error.nodeId }}）
- **发生时间**：{{ $now }}

### 证书信息

- **主域名**：{{ $certificate.commonName }}
- **包含域名**：{{ $certificate.subjectAltNames }}
- **生效时间**：{{ $certificate.notBefore }}
- **过期时间**：{{ $certificate.notAfter }}
- **剩余有效期**：{{ $certificate.daysLeft }} 天（{{ $certificate.hoursLeft }} 小时）

### 错误信息

{{ $error.message }}

请检查部署目标配置和网络连通性，修复后重新运行工作流。`,
		},
	}
}

func builtinNotifyTemplateRecords() []any {
	presets := builtinNotifyTemplates()
	records := make([]any, 0, len(presets))
	for _, preset := range presets {
		records = append(records, map[string]any{
			"name":    preset.Name,
			"subject": preset.Subject,
			"message": preset.Message,
		})
	}
	return records
}

// seedBuiltinNotifyTemplates adds the built-in example notification templates
// to the notifyTemplate settings record without overwriting or removing any
// existing template. New installations get a new settings record, while
// existing installations append only the presets whose names are missing.
func seedBuiltinNotifyTemplates(app core.App) error {
	collection, err := app.FindCollectionByNameOrId("settings")
	if err != nil {
		return err
	}

	records, err := app.FindAllRecords(collection)
	if err != nil {
		return err
	}

	var record *core.Record
	for _, item := range records {
		if item.GetString("name") == builtinNotifyTemplateSettingsName {
			record = item
			break
		}
	}

	if record == nil {
		record = core.NewRecord(collection)
		record.Set("name", builtinNotifyTemplateSettingsName)
		record.Set("content", map[string]any{"templates": builtinNotifyTemplateRecords()})
		return app.Save(record)
	}

	content := make(map[string]any)
	if err := record.UnmarshalJSONField("content", &content); err != nil {
		return fmt.Errorf("settings '%s' has malformed content: %w", builtinNotifyTemplateSettingsName, err)
	}
	if content == nil {
		content = make(map[string]any)
	}

	var templates []any
	if rawTemplates, ok := content["templates"]; ok && rawTemplates != nil {
		parsed, ok := rawTemplates.([]any)
		if !ok {
			return fmt.Errorf("settings '%s' has an invalid 'templates' field", builtinNotifyTemplateSettingsName)
		}
		templates = parsed
	}

	existingNames := make(map[string]struct{}, len(templates))
	for _, item := range templates {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name, ok := entry["name"].(string); ok {
			existingNames[strings.TrimSpace(name)] = struct{}{}
		}
	}

	added := 0
	for _, preset := range builtinNotifyTemplates() {
		if _, exists := existingNames[strings.TrimSpace(preset.Name)]; exists {
			continue
		}
		templates = append(templates, map[string]any{
			"name":    preset.Name,
			"subject": preset.Subject,
			"message": preset.Message,
		})
		added++
	}
	if added == 0 {
		return nil
	}

	content["templates"] = templates
	record.Set("content", content)
	return app.Save(record)
}

func init() {
	m.Register(func(app core.App) error {
		tracer := NewTracer("v0.4.42")
		tracer.Printf("go ...")

		if err := seedBuiltinNotifyTemplates(app); err != nil {
			return err
		}

		tracer.Printf("done")
		return nil
	}, func(app core.App) error {
		return errors.ErrUnsupported
	})
}
