package dns

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// Provider is implemented by DNS provider adapters that support management.
type Provider interface {
	ListZones(ctx context.Context) ([]RemoteZone, error)
	ListRecords(ctx context.Context, zone RemoteZoneRef) ([]RemoteRecord, error)
	CreateRecord(ctx context.Context, zone RemoteZoneRef, input RecordInput) (*RemoteRecord, error)
	UpdateRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, input RecordInput) error
	DeleteRecord(ctx context.Context, zone RemoteZoneRef, current RemoteRecord) error
	SetRecordEnabled(ctx context.Context, zone RemoteZoneRef, current RemoteRecord, enabled bool) error
	ListLines(ctx context.Context, zone RemoteZoneRef) ([]Line, error)
}

// ProviderDefinition describes a DNS management provider.
type ProviderDefinition struct {
	ProviderKey    string
	AccessProvider string
	DisplayName    string
	Description    string
	Capabilities   ProviderCapabilities
	NewProvider    func(config map[string]any) (Provider, error)
}

var (
	providerMu          sync.RWMutex
	providerDefinitions = map[string]ProviderDefinition{}
)

func registerProvider(def ProviderDefinition) {
	providerMu.Lock()
	defer providerMu.Unlock()
	def.Capabilities.ProviderKey = def.ProviderKey
	def.Capabilities.AccessProvider = def.AccessProvider
	def.Capabilities.DisplayName = def.DisplayName
	def.Capabilities.Description = def.Description
	if def.Capabilities.DefaultLineID == "" {
		def.Capabilities.DefaultLineID = "default"
	}
	if len(def.Capabilities.Lines) == 0 {
		def.Capabilities.Lines = []Line{{ID: "default", Name: "默认"}}
	}
	providerDefinitions[def.ProviderKey] = def
}

// ListProviderCapabilities returns all registered DNS management providers.
func ListProviderCapabilities() []ProviderCapabilities {
	providerMu.RLock()
	defer providerMu.RUnlock()
	keys := make([]string, 0, len(providerDefinitions))
	for k := range providerDefinitions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]ProviderCapabilities, 0, len(keys))
	for _, k := range keys {
		out = append(out, cloneCapabilities(providerDefinitions[k].Capabilities))
	}
	return out
}

func cloneCapabilities(c ProviderCapabilities) ProviderCapabilities {
	copyCaps := c
	copyCaps.RecordTypes = append([]string(nil), c.RecordTypes...)
	copyCaps.WritableRecordTypes = append([]string(nil), c.WritableRecordTypes...)
	copyCaps.PriorityTypes = append([]string(nil), c.PriorityTypes...)
	copyCaps.ProxyTypes = append([]string(nil), c.ProxyTypes...)
	copyCaps.Lines = append([]Line(nil), c.Lines...)
	return copyCaps
}

func GetProviderDefinition(providerKey string) (ProviderDefinition, bool) {
	providerMu.RLock()
	defer providerMu.RUnlock()
	def, ok := providerDefinitions[providerKey]
	return def, ok
}

func GetProviderCapabilities(providerKey string) (ProviderCapabilities, bool) {
	def, ok := GetProviderDefinition(providerKey)
	if !ok {
		return ProviderCapabilities{}, false
	}
	return cloneCapabilities(def.Capabilities), true
}

func NewProvider(providerKey string, config map[string]any) (Provider, error) {
	def, ok := GetProviderDefinition(providerKey)
	if !ok {
		return nil, Unsupported(fmt.Sprintf("服务商 %s 暂不支持 DNS 解析管理", providerKey))
	}
	if def.NewProvider == nil {
		return nil, Unsupported(fmt.Sprintf("服务商 %s 暂不支持 DNS 解析管理", providerKey))
	}
	return def.NewProvider(config)
}

func IsSupportedProvider(providerKey string) bool {
	def, ok := GetProviderDefinition(providerKey)
	return ok && def.NewProvider != nil
}

func stringConfig(config map[string]any, key string) string {
	if config == nil {
		return ""
	}
	if v, ok := config[key]; ok {
		switch t := v.(type) {
		case string:
			return t
		case fmt.Stringer:
			return t.String()
		}
	}
	return ""
}

func intConfig(config map[string]any, key string) (int, bool) {
	if config == nil {
		return 0, false
	}
	switch t := config[key].(type) {
	case int:
		return t, true
	case int32:
		return int(t), true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	}
	return 0, false
}

func containsString(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func cloneIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	out := *v
	return &out
}

func cloneBoolPtr(v *bool) *bool {
	if v == nil {
		return nil
	}
	out := *v
	return &out
}

func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }
