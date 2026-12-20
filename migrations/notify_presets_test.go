package migrations

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

type notifyTemplateContent struct {
	Templates []struct {
		Name    string `json:"name"`
		Subject string `json:"subject"`
		Message string `json:"message"`
	} `json:"templates"`
	Extra any `json:"extra"`
}

func newMigratedTestApp(t *testing.T) core.App {
	t.Helper()

	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	if err := app.RunAppMigrations(); err != nil {
		t.Fatalf("run app migrations: %v", err)
	}
	return app
}

func findNotifyTemplatesRecord(t *testing.T, app core.App) *core.Record {
	t.Helper()

	collection, err := app.FindCollectionByNameOrId("settings")
	if err != nil {
		t.Fatalf("find settings collection: %v", err)
	}
	records, err := app.FindAllRecords(collection)
	if err != nil {
		t.Fatalf("find settings records: %v", err)
	}
	for _, record := range records {
		if record.GetString("name") == builtinNotifyTemplateSettingsName {
			return record
		}
	}
	t.Fatalf("settings record %q not found", builtinNotifyTemplateSettingsName)
	return nil
}

func decodeNotifyTemplateContent(t *testing.T, record *core.Record) notifyTemplateContent {
	t.Helper()

	var content notifyTemplateContent
	if err := record.UnmarshalJSONField("content", &content); err != nil {
		t.Fatalf("decode content: %v", err)
	}
	return content
}

func TestFreshDatabaseSeedsBuiltinNotifyTemplates(t *testing.T) {
	app := newMigratedTestApp(t)

	record := findNotifyTemplatesRecord(t, app)
	content := decodeNotifyTemplateContent(t, record)
	if len(content.Templates) != 2 {
		t.Fatalf("templates = %d, want 2", len(content.Templates))
	}

	wantNames := []string{"申请证书失败", "部署证书失败"}
	for i, wantName := range wantNames {
		template := content.Templates[i]
		if template.Name != wantName {
			t.Fatalf("template[%d].Name = %q, want %q", i, template.Name, wantName)
		}
		if template.Subject == "" || template.Message == "" {
			t.Fatalf("template %q has empty subject or message", wantName)
		}
	}
	if content.Templates[0].Message == "" || content.Templates[1].Message == "" {
		t.Fatal("preset messages must not be empty")
	}
}

func TestSeedBuiltinNotifyTemplatesPreservesExistingTemplates(t *testing.T) {
	app := newMigratedTestApp(t)

	record := findNotifyTemplatesRecord(t, app)
	record.Set("content", map[string]any{
		"templates": []any{
			map[string]any{"name": "我的模板", "subject": "custom subject", "message": "custom message"},
			map[string]any{"name": "申请证书失败", "subject": "my edited subject", "message": "my edited message"},
		},
		"extra": "keep me",
	})
	if err := app.Save(record); err != nil {
		t.Fatalf("save customized settings: %v", err)
	}

	if err := seedBuiltinNotifyTemplates(app); err != nil {
		t.Fatalf("seed builtin templates: %v", err)
	}
	content := decodeNotifyTemplateContent(t, findNotifyTemplatesRecord(t, app))
	if len(content.Templates) != 3 {
		t.Fatalf("templates = %d, want 3", len(content.Templates))
	}
	if content.Templates[0].Name != "我的模板" || content.Templates[0].Subject != "custom subject" {
		t.Fatalf("existing custom template was modified: %+v", content.Templates[0])
	}
	if content.Templates[1].Name != "申请证书失败" || content.Templates[1].Subject != "my edited subject" {
		t.Fatalf("existing preset was overwritten: %+v", content.Templates[1])
	}
	if content.Templates[2].Name != "部署证书失败" {
		t.Fatalf("missing preset was not appended: %+v", content.Templates[2])
	}
	if content.Extra != "keep me" {
		t.Fatalf("unknown settings content was not preserved: %v", content.Extra)
	}

	// Running the seed again must not duplicate templates.
	if err := seedBuiltinNotifyTemplates(app); err != nil {
		t.Fatalf("seed builtin templates second time: %v", err)
	}
	content = decodeNotifyTemplateContent(t, findNotifyTemplatesRecord(t, app))
	if len(content.Templates) != 3 {
		t.Fatalf("templates after second seed = %d, want 3", len(content.Templates))
	}
}

func TestDeletedBuiltinNotifyTemplateStaysDeletedAfterMigrationRerun(t *testing.T) {
	app := newMigratedTestApp(t)

	record := findNotifyTemplatesRecord(t, app)
	content := decodeNotifyTemplateContent(t, record)
	record.Set("content", map[string]any{
		"templates": []any{
			map[string]any{
				"name":    content.Templates[1].Name,
				"subject": content.Templates[1].Subject,
				"message": content.Templates[1].Message,
			},
		},
	})
	if err := app.Save(record); err != nil {
		t.Fatalf("save settings after deleting a preset: %v", err)
	}

	applied, err := core.NewMigrationsRunner(app, core.AppMigrations).Up()
	if err != nil {
		t.Fatalf("rerun migrations: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("rerun should apply no migrations, got %v", applied)
	}
	content = decodeNotifyTemplateContent(t, findNotifyTemplatesRecord(t, app))
	if len(content.Templates) != 1 || content.Templates[0].Name != "部署证书失败" {
		t.Fatalf("deleted preset was unexpectedly restored: %+v", content.Templates)
	}
}
