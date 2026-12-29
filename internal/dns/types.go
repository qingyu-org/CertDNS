package dns

import (
	"time"
)

// ProviderCapabilities describes what a DNS provider integration supports.
// The frontend uses these flags to decide which record fields are editable.
type ProviderCapabilities struct {
	ProviderKey          string   `json:"providerKey"`
	AccessProvider       string   `json:"accessProvider"`
	DisplayName          string   `json:"displayName"`
	Description          string   `json:"description"`
	RecordTypes          []string `json:"recordTypes"`
	WritableRecordTypes  []string `json:"writableRecordTypes"`
	SupportsAutoTTL      bool     `json:"supportsAutoTtl"`
	MinTTL               int      `json:"minTtl"`
	MaxTTL               int      `json:"maxTtl"`
	DefaultTTL           int      `json:"defaultTtl"`
	SupportsNativeToggle bool     `json:"supportsNativeToggle"`
	SupportsProxied      bool     `json:"supportsProxied"`
	SupportsLine         bool     `json:"supportsLine"`
	SupportsWeight       bool     `json:"supportsWeight"`
	SupportsRemark       bool     `json:"supportsRemark"`
	SupportsPort         bool     `json:"supportsPort"`
	PriorityTypes        []string `json:"priorityTypes"`
	ProxyTypes           []string `json:"proxyTypes"`
	DefaultLineID        string   `json:"defaultLineId"`
	Lines                []Line   `json:"lines,omitempty"`
}

// ZoneTTLPolicy describes provider-reported TTL limits for a managed zone.
// Zero values mean that the provider capability default is kept.
type ZoneTTLPolicy struct {
	MinTTL     int `json:"minTtl,omitempty"`
	MaxTTL     int `json:"maxTtl,omitempty"`
	DefaultTTL int `json:"defaultTtl,omitempty"`
}

// Line is a DNS resolution line (e.g. default, telecom, unicom).
type Line struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
}

// RemoteZone is a zone as returned by a provider.
type RemoteZone struct {
	ExternalID      string
	Name            string
	Nameservers     []string
	RemoteCreatedAt *time.Time
	RecordCount     int
}

// RemoteZoneRef identifies a managed zone when calling a provider.
type RemoteZoneRef struct {
	ExternalID string
	Name       string
}

// RemoteRecord is a normalized DNS record returned by a provider.
type RemoteRecord struct {
	ExternalID     string
	Name           string
	Type           string
	Value          string
	TTL            int
	Priority       *int
	Weight         *int
	Port           *int
	LineID         string
	LineName       string
	Enabled        bool
	Proxied        *bool
	Proxiable      bool
	Remark         string
	ReadOnly       bool
	ReadOnlyReason string
}

// RecordInput is the normalized payload for creating or updating a record.
type RecordInput struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Value    string `json:"value"`
	TTL      *int   `json:"ttl"`
	Priority *int   `json:"priority"`
	Weight   *int   `json:"weight"`
	Port     *int   `json:"port"`
	LineID   string `json:"lineId"`
	Proxied  *bool  `json:"proxied"`
	Remark   string `json:"remark"`
}

// DnsAccount links an upstream access to a DNS management product.
type DnsAccount struct {
	ID               string                `json:"id"`
	AccessID         string                `json:"accessId"`
	AccessName       string                `json:"accessName"`
	AccessProvider   string                `json:"accessProvider"`
	ProviderKey      string                `json:"providerKey"`
	ProviderName     string                `json:"providerName"`
	Enabled          bool                  `json:"enabled"`
	ManagedZoneCount int                   `json:"managedZoneCount"`
	LastDiscoveryAt  *time.Time            `json:"lastDiscoveryAt"`
	LastSyncAt       *time.Time            `json:"lastSyncAt"`
	LastErrorKey     string                `json:"lastErrorKey"`
	CreatedAt        time.Time             `json:"createdAt"`
	UpdatedAt        time.Time             `json:"updatedAt"`
	Capabilities     *ProviderCapabilities `json:"capabilities,omitempty"`
	AccessConfigured bool                  `json:"accessConfigured"`
	AccessDeleted    bool                  `json:"accessDeleted"`
	AccessReserved   string                `json:"accessReserved"`
}

// DiscoveryZone is one remote domain candidate returned during onboarding.
type DiscoveryZone struct {
	ExternalID  string   `json:"externalId"`
	Name        string   `json:"name"`
	Managed     bool     `json:"managed"`
	ZoneID      string   `json:"zoneId,omitempty"`
	State       string   `json:"state,omitempty"`
	Nameservers []string `json:"nameservers,omitempty"`
	RecordCount int      `json:"recordCount,omitempty"`
}

// RegistrationInfo holds domain registration dates.
type RegistrationInfo struct {
	RegisteredAt *time.Time `json:"registeredAt"`
	ExpiresAt    *time.Time `json:"expiresAt"`
	Source       string     `json:"source"` // unknown | rdap | whois | rdap-parent | whois-parent | manual
	CheckedAt    *time.Time `json:"checkedAt"`
	Locked       bool       `json:"locked"`
}

// DnsZone is a managed zone.
type DnsZone struct {
	ID              string           `json:"id"`
	AccountID       string           `json:"accountId"`
	AccessID        string           `json:"accessId"`
	AccessName      string           `json:"accessName"`
	AccessProvider  string           `json:"accessProvider"`
	AccessDeleted   bool             `json:"accessDeleted"`
	ProviderKey     string           `json:"providerKey"`
	ProviderName    string           `json:"providerName"`
	ExternalID      string           `json:"externalId"`
	Name            string           `json:"name"`
	State           string           `json:"state"` // active | sync_warning | sync_error
	RecordCount     int              `json:"recordCount"`
	SnapshotVersion int              `json:"snapshotVersion"`
	LastSyncAt      *time.Time       `json:"lastSyncAt"`
	LastErrorKey    string           `json:"lastErrorKey"`
	Nameservers     []string         `json:"nameservers"`
	RemoteCreatedAt *time.Time       `json:"remoteCreatedAt"`
	Registration    RegistrationInfo `json:"registration"`
	ReminderEnabled bool             `json:"reminderEnabled"`
	ReminderDays    int              `json:"reminderDays"`
	Remark          string           `json:"remark"`
	ManagedAt       time.Time        `json:"managedAt"`
	Version         int              `json:"version"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
	ExpiryState     string           `json:"expiryState"` // unknown | ok | within_30d | within_7d | expired
	DaysRemaining   *int             `json:"daysRemaining"`
}

// DnsRecord is a cached record snapshot entry.
type DnsRecord struct {
	ID             string       `json:"id"`
	ZoneID         string       `json:"zoneId"`
	ExternalID     string       `json:"externalId"`
	Name           string       `json:"name"`
	FQDN           string       `json:"fqdn"`
	Type           string       `json:"type"`
	Value          string       `json:"value"`
	TTL            int          `json:"ttl"`
	Priority       *int         `json:"priority"`
	Weight         *int         `json:"weight"`
	Port           *int         `json:"port"`
	LineID         string       `json:"lineId"`
	LineName       string       `json:"lineName"`
	Enabled        bool         `json:"enabled"`
	Proxied        *bool        `json:"proxied"`
	Proxiable      bool         `json:"proxiable"`
	Remark         string       `json:"remark"`
	ReadOnly       bool         `json:"readOnly"`
	ReadOnlyReason string       `json:"readOnlyReason"`
	Fingerprint    string       `json:"fingerprint"`
	Version        int          `json:"version"`
	ObservedAt     time.Time    `json:"observedAt"`
	SyncWarning    *SyncWarning `json:"syncWarning,omitempty"`
}

// SyncWarning reports that a remote mutation succeeded but the local snapshot
// could not be refreshed afterwards.
type SyncWarning struct {
	Key       string `json:"key"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable,omitempty"`
}

// DnsAuditLog is an append-only operation log entry.
type DnsAuditLog struct {
	ID           string    `json:"id"`
	OccurredAt   time.Time `json:"occurredAt"`
	ActorType    string    `json:"actorType"`
	ActorID      string    `json:"actorId"`
	ActorLabel   string    `json:"actorLabel"`
	Action       string    `json:"action"`
	Source       string    `json:"source"`
	AccountID    string    `json:"accountId"`
	ZoneID       string    `json:"zoneId"`
	ZoneName     string    `json:"zoneName"`
	RecordID     string    `json:"recordId"`
	RecordName   string    `json:"recordName"`
	RecordType   string    `json:"recordType"`
	RecordValue  string    `json:"recordValue"`
	Result       string    `json:"result"`
	ErrorKey     string    `json:"errorKey"`
	ErrorMessage string    `json:"errorMessage"`
	Detail       string    `json:"detail"`
	RequestID    string    `json:"requestId"`
}

// DnsSettings are global DNS management settings.
type DnsSettings struct {
	ReminderEnabled       bool     `json:"reminderEnabled"`
	ThresholdDays         []int    `json:"thresholdDays"`
	NotificationAccessIDs []string `json:"notificationAccessIds"`
	Version               int      `json:"version"`
}

// DnsSummary is the dashboard summary payload.
type DnsSummary struct {
	ManagedZones  int `json:"managedZones"`
	TotalRecords  int `json:"totalRecords"`
	Expired       int `json:"expired"`
	Within7Days   int `json:"within7Days"`
	Within30Days  int `json:"within30Days"`
	ExpiryUnknown int `json:"expiryUnknown"`
	SyncErrors    int `json:"syncErrors"`
	SyncWarnings  int `json:"syncWarnings"`
	Accounts      int `json:"accounts"`
}

// PageResult is the standard paginated response payload.
type PageResult[T any] struct {
	Items      []T `json:"items"`
	Page       int `json:"page"`
	PerPage    int `json:"perPage"`
	TotalItems int `json:"totalItems"`
	TotalPages int `json:"totalPages"`
}

// RecordBatchItemResult reports the outcome of one batch item.
type RecordBatchItemResult struct {
	RecordID   string `json:"recordId"`
	RecordName string `json:"name"`
	RecordType string `json:"type"`
	Value      string `json:"value"`
	Success    bool   `json:"success"`
	ErrorKey   string `json:"errorKey,omitempty"`
	Message    string `json:"message,omitempty"`
}

// RecordBatchResult is the result of a synchronous batch operation.
type RecordBatchResult struct {
	Operation   string                  `json:"operation"`
	Succeeded   int                     `json:"succeeded"`
	Failed      int                     `json:"failed"`
	Items       []RecordBatchItemResult `json:"items"`
	SyncWarning *SyncWarning            `json:"syncWarning,omitempty"`
}

// DiscoveryResult is returned by remote zone discovery.
type DiscoveryResult struct {
	AccessID     string          `json:"accessId"`
	ProviderKey  string          `json:"providerKey"`
	ProviderName string          `json:"providerName"`
	Zones        []DiscoveryZone `json:"zones"`
	FetchedAt    time.Time       `json:"fetchedAt"`
}

// RelatedCertificate is a certificate linked to a managed zone.
type RelatedCertificate struct {
	ID               string     `json:"id"`
	SubjectName      string     `json:"subjectName"`
	SubjectAltNames  []string   `json:"subjectAltNames"`
	IssuerName       string     `json:"issuerName"`
	ValidityNotAfter *time.Time `json:"validityNotAfter"`
	IsRevoked        bool       `json:"isRevoked"`
	WorkflowID       string     `json:"workflowId"`
	MatchedNames     []string   `json:"matchedNames"`
}
