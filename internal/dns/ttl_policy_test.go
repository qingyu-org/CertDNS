package dns

import (
	"context"
	"errors"
	"testing"
)

type plainProviderStub struct {
	Provider
}

type ttlPolicyStubProvider struct {
	Provider
	policy ZoneTTLPolicy
	err    error
	called bool
	zone   RemoteZoneRef
}

func (p *ttlPolicyStubProvider) ZoneTTLPolicy(_ context.Context, zone RemoteZoneRef) (ZoneTTLPolicy, error) {
	p.called = true
	p.zone = zone
	return p.policy, p.err
}

func TestResolveZoneCapabilities(t *testing.T) {
	base := ProviderCapabilities{
		MinTTL:     600,
		MaxTTL:     86400,
		DefaultTTL: 600,
		Lines:      []Line{{ID: "default", Name: "默认"}},
	}

	t.Run("uses live min ttl and clamps default", func(t *testing.T) {
		provider := &ttlPolicyStubProvider{policy: ZoneTTLPolicy{MinTTL: 60, DefaultTTL: 30}}
		got := resolveZoneCapabilities(context.Background(), provider, RemoteZoneRef{ExternalID: "z1", Name: "example.com"}, base)
		if !provider.called || provider.zone.Name != "example.com" {
			t.Fatalf("expected live policy lookup for zone, got called=%v zone=%+v", provider.called, provider.zone)
		}
		if got.MinTTL != 60 || got.DefaultTTL != 60 || got.MaxTTL != 86400 {
			t.Fatalf("unexpected capabilities: %+v", got)
		}
		if base.MinTTL != 600 || base.DefaultTTL != 600 {
			t.Fatalf("static capabilities were mutated: %+v", base)
		}
	})

	t.Run("uses live default ttl within range", func(t *testing.T) {
		baseAuto := base
		baseAuto.MinTTL = 1
		provider := &ttlPolicyStubProvider{policy: ZoneTTLPolicy{MinTTL: 1, DefaultTTL: 300}}
		got := resolveZoneCapabilities(context.Background(), provider, RemoteZoneRef{Name: "example.com"}, baseAuto)
		if got.MinTTL != 1 || got.DefaultTTL != 300 || got.MaxTTL != 86400 {
			t.Fatalf("unexpected capabilities: %+v", got)
		}
	})

	t.Run("clamps default to max ttl", func(t *testing.T) {
		provider := &ttlPolicyStubProvider{policy: ZoneTTLPolicy{MinTTL: 1, DefaultTTL: 900, MaxTTL: 600}}
		got := resolveZoneCapabilities(context.Background(), provider, RemoteZoneRef{}, base)
		if got.MinTTL != 1 || got.MaxTTL != 600 || got.DefaultTTL != 600 {
			t.Fatalf("unexpected capabilities: %+v", got)
		}
	})

	t.Run("propagates max ttl when min exceeds it", func(t *testing.T) {
		provider := &ttlPolicyStubProvider{policy: ZoneTTLPolicy{MinTTL: 1200, MaxTTL: 600}}
		got := resolveZoneCapabilities(context.Background(), provider, RemoteZoneRef{}, base)
		if got.MinTTL != 1200 || got.MaxTTL != 1200 || got.DefaultTTL != 1200 {
			t.Fatalf("unexpected capabilities: %+v", got)
		}
	})

	t.Run("keeps auto ttl default", func(t *testing.T) {
		baseAuto := base
		baseAuto.SupportsAutoTTL = true
		baseAuto.DefaultTTL = 1
		provider := &ttlPolicyStubProvider{policy: ZoneTTLPolicy{MinTTL: 60}}
		got := resolveZoneCapabilities(context.Background(), provider, RemoteZoneRef{}, baseAuto)
		if got.MinTTL != 60 || got.DefaultTTL != 1 {
			t.Fatalf("unexpected capabilities: %+v", got)
		}
	})

	t.Run("falls back to static capabilities on error", func(t *testing.T) {
		provider := &ttlPolicyStubProvider{err: errors.New("api unavailable")}
		got := resolveZoneCapabilities(context.Background(), provider, RemoteZoneRef{}, base)
		if got.MinTTL != 600 || got.DefaultTTL != 600 || got.MaxTTL != 86400 {
			t.Fatalf("unexpected capabilities: %+v", got)
		}
	})

	t.Run("keeps static capabilities for empty policy", func(t *testing.T) {
		got := resolveZoneCapabilities(context.Background(), &ttlPolicyStubProvider{}, RemoteZoneRef{}, base)
		if got.MinTTL != 600 || got.DefaultTTL != 600 || got.MaxTTL != 86400 {
			t.Fatalf("unexpected capabilities: %+v", got)
		}
	})

	t.Run("skips providers without live policy", func(t *testing.T) {
		got := resolveZoneCapabilities(context.Background(), &plainProviderStub{}, RemoteZoneRef{}, base)
		if got.MinTTL != 600 || got.DefaultTTL != 600 || got.MaxTTL != 86400 {
			t.Fatalf("unexpected capabilities: %+v", got)
		}
	})
}

func TestProviderTTLPolicyFallbacks(t *testing.T) {
	if got := tencentMinTTLForGrade("DP_FREE"); got != 600 {
		t.Fatalf("DP_FREE min TTL = %d, want 600", got)
	}
	if got := tencentMinTTLForGrade("dp_plus"); got != 60 {
		t.Fatalf("dp_plus min TTL = %d, want 60", got)
	}
	if got := tencentMinTTLForGrade("DP_ULTRA"); got != 1 {
		t.Fatalf("DP_ULTRA min TTL = %d, want 1", got)
	}
	if got := tencentMinTTLForGrade("D_PLUS"); got != 1 {
		t.Fatalf("D_PLUS min TTL = %d, want 1", got)
	}
	if got := tencentMinTTLForGrade("D_EXTRA"); got != 60 {
		t.Fatalf("D_EXTRA min TTL = %d, want 60", got)
	}
	if got := tencentMinTTLForGrade("UNKNOWN"); got != 0 {
		t.Fatalf("UNKNOWN min TTL = %d, want 0", got)
	}
	if got := aliyunVersionMinTTL("mianfei"); got != 600 {
		t.Fatalf("mianfei min TTL = %d, want 600", got)
	}
	if got := aliyunVersionMinTTL("version_enterprise_advanced"); got != 1 {
		t.Fatalf("version_enterprise_advanced min TTL = %d, want 1", got)
	}
	if got := aliyunVersionMinTTL("unknown"); got != 0 {
		t.Fatalf("unknown min TTL = %d, want 0", got)
	}
}
