package dns

import "time"

// Actor identifies who triggered a DNS management operation.
type Actor struct {
	Type  string
	ID    string
	Label string
}

// ManageZoneRef identifies a remote zone selected for management.
type ManageZoneRef struct {
	ExternalID string `json:"externalId"`
	Name       string `json:"name"`
}

// ManageZonesRequest is the payload for onboarding remote zones.
type ManageZonesRequest struct {
	AccessID string          `json:"accessId"`
	Zones    []ManageZoneRef `json:"zones"`
}

// ZoneBatchItemResult reports the outcome of one zone in a batch operation.
type ZoneBatchItemResult struct {
	ZoneID    string `json:"zoneId"`
	Name      string `json:"name"`
	Success   bool   `json:"success"`
	ErrorKey  string `json:"errorKey,omitempty"`
	Message   string `json:"message,omitempty"`
	Retryable bool   `json:"retryable,omitempty"`
}

// ZoneBatchResult is returned by manage, unmanage and batch sync operations.
type ZoneBatchResult struct {
	Operation string                `json:"operation"`
	Succeeded int                   `json:"succeeded"`
	Failed    int                   `json:"failed"`
	Items     []ZoneBatchItemResult `json:"items"`
}

// ZoneListFilter holds query options for the managed zone list.
type ZoneListFilter struct {
	Keyword     string `json:"keyword"`
	AccountID   string `json:"accountId"`
	ProviderKey string `json:"providerKey"`
	State       string `json:"state"`
	Expiry      string `json:"expiry"`
	Page        int    `json:"page"`
	PerPage     int    `json:"perPage"`
	SortBy      string `json:"sortBy"`
	SortOrder   string `json:"sortOrder"`
}

// RecordListFilter holds query options for the record list.
type RecordListFilter struct {
	Keyword   string `json:"keyword"`
	Type      string `json:"type"`
	LineID    string `json:"lineId"`
	Status    string `json:"status"`
	ReadOnly  string `json:"readOnly"`
	Page      int    `json:"page"`
	PerPage   int    `json:"perPage"`
	SortBy    string `json:"sortBy"`
	SortOrder string `json:"sortOrder"`
}

// RegistrationInput allows manual adjustment of domain registration dates.
type RegistrationInput struct {
	RegisteredAt *string `json:"registeredAt"`
	ExpiresAt    *string `json:"expiresAt"`
	Locked       *bool   `json:"locked"`
	Clear        bool    `json:"clear"`
}

// UpdateZoneRequest updates zone-level settings or registration information.
type UpdateZoneRequest struct {
	ExpectedVersion *int               `json:"expectedVersion"`
	ReminderEnabled *bool              `json:"reminderEnabled"`
	ReminderDays    *int               `json:"reminderDays"`
	Remark          *string            `json:"remark"`
	Registration    *RegistrationInput `json:"registration"`
	RefreshRDAP     bool               `json:"refreshRdap"`
}

// UpdateRecordRequest updates an existing DNS record with optimistic checks.
type UpdateRecordRequest struct {
	ExpectedFingerprint string      `json:"expectedFingerprint"`
	ExpectedVersion     *int        `json:"expectedVersion"`
	Input               RecordInput `json:"input"`
}

// RecordTarget identifies a record within a batch operation.
type RecordTarget struct {
	RecordID            string `json:"recordId"`
	ExpectedFingerprint string `json:"expectedFingerprint"`
}

// BatchRecordsRequest performs a synchronous batch operation on records.
type BatchRecordsRequest struct {
	Operation string         `json:"operation"`
	Targets   []RecordTarget `json:"targets"`
	TTL       *int           `json:"ttl"`
}

// UpdateSettingsRequest updates global DNS reminder settings.
type UpdateSettingsRequest struct {
	ReminderEnabled       *bool     `json:"reminderEnabled"`
	ThresholdDays         *[]int    `json:"thresholdDays"`
	NotificationAccessIDs *[]string `json:"notificationAccessIds"`
}

// ZoneCapabilitiesResponse is returned by the zone capability endpoint.
type ZoneCapabilitiesResponse struct {
	Capabilities ProviderCapabilities `json:"capabilities"`
	Lines        []Line               `json:"lines"`
}

// ZoneLinesResponse is returned by the zone lines endpoint.
type ZoneLinesResponse struct {
	Lines []Line `json:"lines"`
}

// NotificationAccount is a simplified notification access suitable for selection.
type NotificationAccount struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
}

// ReminderRunResult reports a reminder dispatch run.
type ReminderRunResult struct {
	Checked  int    `json:"checked"`
	Sent     int    `json:"sent"`
	Failed   int    `json:"failed"`
	Skipped  int    `json:"skipped"`
	Finished string `json:"finishedAt"`
}

// MaintenanceResult summarizes scheduled maintenance work.
type MaintenanceResult struct {
	RDAPChecked int               `json:"rdapChecked"`
	RDAPUpdated int               `json:"rdapUpdated"`
	RDAPFailed  int               `json:"rdapFailed"`
	SyncZones   int               `json:"syncZones"`
	SyncFailed  int               `json:"syncFailed"`
	Reminders   ReminderRunResult `json:"reminders"`
	FinishedAt  time.Time         `json:"finishedAt"`
}
