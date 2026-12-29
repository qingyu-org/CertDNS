package dns

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"qingyu-certdns/internal/app"
)

// DnsRepository persists DNS management data in SQLite tables prefixed with qdns_.
type DnsRepository struct {
	db dbx.Builder
}

func NewDnsRepository() *DnsRepository {
	return &DnsRepository{}
}

func NewDnsRepositoryWithDB(db dbx.Builder) *DnsRepository {
	return &DnsRepository{db: db}
}

func (r *DnsRepository) builder() dbx.Builder {
	if r != nil && r.db != nil {
		return r.db
	}
	return app.GetDB()
}

// NewDnsID generates a compact prefixed random identifier.
func NewDnsID(prefix string) string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return prefix + "_" + hex.EncodeToString([]byte(time.Now().UTC().Format("150405.000000")))
	}
	return prefix + "_" + hex.EncodeToString(b)
}

const dbTimeLayout = time.RFC3339Nano

func dbFormatTime(t time.Time) string {
	return t.UTC().Format(dbTimeLayout)
}

func dbFormatTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return dbFormatTime(*t)
}

func dbParseTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if t, err := time.Parse(dbTimeLayout, s); err == nil {
		return &t
	}
	if t, ok := parseTimeFlexible(s); ok {
		return &t
	}
	return nil
}

func dbBoolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func dbBoolPtr(v *bool) any {
	if v == nil {
		return nil
	}
	if *v {
		return 1
	}
	return 0
}

func dbIntPtr(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

func dbNullInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func dbNullBool(n sql.NullInt64) *bool {
	if !n.Valid {
		return nil
	}
	v := n.Int64 != 0
	return &v
}

func dbNullTime(n sql.NullString) *time.Time {
	if !n.Valid {
		return nil
	}
	return dbParseTime(n.String)
}

// --- accounts ---

const accountColumns = `id, access_id, enabled, last_discovery_at, last_sync_at, last_error_key, created_at, updated_at`

func scanAccount(sc rowScanner) (*DnsAccount, error) {
	var a DnsAccount
	var enabled int
	var lastDiscovery, lastSync, createdAt, updatedAt sql.NullString
	if err := sc.Scan(&a.ID, &a.AccessID, &enabled, &lastDiscovery, &lastSync, &a.LastErrorKey, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	a.Enabled = enabled != 0
	a.LastDiscoveryAt = dbNullTime(lastDiscovery)
	a.LastSyncAt = dbNullTime(lastSync)
	if t := dbNullTime(createdAt); t != nil {
		a.CreatedAt = *t
	}
	if t := dbNullTime(updatedAt); t != nil {
		a.UpdatedAt = *t
	}
	return &a, nil
}

// ListAccounts returns all DNS management account registrations.
func (r *DnsRepository) ListAccounts(ctx context.Context) ([]DnsAccount, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + accountColumns + ` FROM qdns_account ORDER BY created_at ASC`).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DnsAccount{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *DnsRepository) GetAccount(ctx context.Context, id string) (*DnsAccount, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + accountColumns + ` FROM qdns_account WHERE id = {:id}`).
		Bind(dbx.Params{"id": id}).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, NotFound("DNS 管理账户不存在")
	}
	a, err := scanAccount(rows)
	if err != nil {
		return nil, err
	}
	return a, rows.Err()
}

func (r *DnsRepository) GetAccountByAccessID(ctx context.Context, accessID string) (*DnsAccount, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + accountColumns + ` FROM qdns_account WHERE access_id = {:accessId}`).
		Bind(dbx.Params{"accessId": accessID}).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	a, err := scanAccount(rows)
	if err != nil {
		return nil, err
	}
	return a, rows.Err()
}

// EnsureAccount creates a qdns_account row for the access when missing.
func (r *DnsRepository) EnsureAccount(ctx context.Context, accessID string, now time.Time) (*DnsAccount, error) {
	if existing, err := r.GetAccountByAccessID(ctx, accessID); err != nil {
		return nil, err
	} else if existing != nil {
		return existing, nil
	}
	acc := &DnsAccount{
		ID:        NewDnsID("dna"),
		AccessID:  accessID,
		Enabled:   true,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
	_, err := r.builder().NewQuery(`INSERT INTO qdns_account (id, access_id, enabled, last_discovery_at, last_sync_at, last_error_key, created_at, updated_at) VALUES ({:id}, {:accessId}, {:enabled}, '', '', '', {:createdAt}, {:updatedAt})`).
		Bind(dbx.Params{
			"id":        acc.ID,
			"accessId":  acc.AccessID,
			"enabled":   dbBoolInt(acc.Enabled),
			"createdAt": dbFormatTime(acc.CreatedAt),
			"updatedAt": dbFormatTime(acc.UpdatedAt),
		}).WithContext(ctx).Execute()
	if err != nil {
		return nil, err
	}
	return acc, nil
}

func (r *DnsRepository) TouchAccountDiscovery(ctx context.Context, accessID string, at time.Time, errKey string) error {
	_, err := r.builder().NewQuery(`UPDATE qdns_account SET last_discovery_at = {:at}, last_error_key = {:errKey}, updated_at = {:at} WHERE access_id = {:accessId}`).
		Bind(dbx.Params{"at": dbFormatTime(at), "errKey": errKey, "accessId": accessID}).WithContext(ctx).Execute()
	return err
}

func (r *DnsRepository) TouchAccountSync(ctx context.Context, accessID string, at time.Time, errKey string) error {
	_, err := r.builder().NewQuery(`UPDATE qdns_account SET last_sync_at = {:at}, last_error_key = {:errKey}, updated_at = {:at} WHERE access_id = {:accessId}`).
		Bind(dbx.Params{"at": dbFormatTime(at), "errKey": errKey, "accessId": accessID}).WithContext(ctx).Execute()
	return err
}

// --- zones ---

const zoneColumns = `id, account_id, access_id, provider_key, external_id, name, state, record_count, snapshot_version, last_sync_at, last_error_key, nameservers, remote_created_at, registered_at, expires_at, registration_source, registration_checked_at, registration_locked, reminder_enabled, reminder_days, remark, managed_at, version, created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanZone(sc rowScanner) (*DnsZone, error) {
	var z DnsZone
	var recordCount int
	var lastSync, remoteCreated, registeredAt, expiresAt, regChecked sql.NullString
	var nameserversRaw string
	var regLocked, reminderEnabled int
	var managedAt, createdAt, updatedAt sql.NullString
	if err := sc.Scan(
		&z.ID, &z.AccountID, &z.AccessID, &z.ProviderKey, &z.ExternalID, &z.Name, &z.State,
		&recordCount, &z.SnapshotVersion, &lastSync, &z.LastErrorKey, &nameserversRaw,
		&remoteCreated, &registeredAt, &expiresAt, &z.Registration.Source, &regChecked,
		&regLocked, &reminderEnabled, &z.ReminderDays, &z.Remark,
		&managedAt, &z.Version, &createdAt, &updatedAt,
	); err != nil {
		return nil, err
	}
	z.RecordCount = recordCount
	z.LastSyncAt = dbNullTime(lastSync)
	z.RemoteCreatedAt = dbNullTime(remoteCreated)
	z.Registration.RegisteredAt = dbNullTime(registeredAt)
	z.Registration.ExpiresAt = dbNullTime(expiresAt)
	z.Registration.CheckedAt = dbNullTime(regChecked)
	z.Registration.Locked = regLocked != 0
	z.ReminderEnabled = reminderEnabled != 0
	if nameserversRaw != "" {
		_ = json.Unmarshal([]byte(nameserversRaw), &z.Nameservers)
	}
	if z.Nameservers == nil {
		z.Nameservers = []string{}
	}
	if t := dbNullTime(managedAt); t != nil {
		z.ManagedAt = *t
	}
	if t := dbNullTime(createdAt); t != nil {
		z.CreatedAt = *t
	}
	if t := dbNullTime(updatedAt); t != nil {
		z.UpdatedAt = *t
	}
	if z.Registration.Source == "" {
		z.Registration.Source = "unknown"
	}
	applyExpiryInfo(&z)
	return &z, nil
}

func (r *DnsRepository) ListZones(ctx context.Context) ([]DnsZone, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + zoneColumns + ` FROM qdns_zone ORDER BY name ASC`).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DnsZone{}
	for rows.Next() {
		z, err := scanZone(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *z)
	}
	return out, rows.Err()
}

func (r *DnsRepository) ListZonesByAccount(ctx context.Context, accountID string) ([]DnsZone, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + zoneColumns + ` FROM qdns_zone WHERE account_id = {:accountId} ORDER BY name ASC`).
		Bind(dbx.Params{"accountId": accountID}).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DnsZone{}
	for rows.Next() {
		z, err := scanZone(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *z)
	}
	return out, rows.Err()
}

func (r *DnsRepository) GetZone(ctx context.Context, id string) (*DnsZone, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + zoneColumns + ` FROM qdns_zone WHERE id = {:id}`).
		Bind(dbx.Params{"id": id}).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, NotFound("纳管域名不存在")
	}
	z, err := scanZone(rows)
	if err != nil {
		return nil, err
	}
	return z, rows.Err()
}

func (r *DnsRepository) GetZoneByAccountExternal(ctx context.Context, accountID, externalID string) (*DnsZone, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + zoneColumns + ` FROM qdns_zone WHERE account_id = {:accountId} AND external_id = {:externalId}`).
		Bind(dbx.Params{"accountId": accountID, "externalId": externalID}).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	z, err := scanZone(rows)
	if err != nil {
		return nil, err
	}
	return z, rows.Err()
}

func (r *DnsRepository) InsertZone(ctx context.Context, z *DnsZone) error {
	nameservers, _ := json.Marshal(z.Nameservers)
	_, err := r.builder().NewQuery(`INSERT INTO qdns_zone (` + zoneColumns + `) VALUES ({:id}, {:accountId}, {:accessId}, {:providerKey}, {:externalId}, {:name}, {:state}, {:recordCount}, {:snapshotVersion}, {:lastSyncAt}, {:lastErrorKey}, {:nameservers}, {:remoteCreatedAt}, {:registeredAt}, {:expiresAt}, {:registrationSource}, {:registrationCheckedAt}, {:registrationLocked}, {:reminderEnabled}, {:reminderDays}, {:remark}, {:managedAt}, {:version}, {:createdAt}, {:updatedAt})`).
		Bind(dbx.Params{
			"id":                    z.ID,
			"accountId":             z.AccountID,
			"accessId":              z.AccessID,
			"providerKey":           z.ProviderKey,
			"externalId":            z.ExternalID,
			"name":                  z.Name,
			"state":                 z.State,
			"recordCount":           z.RecordCount,
			"snapshotVersion":       z.SnapshotVersion,
			"lastSyncAt":            dbFormatTimePtr(z.LastSyncAt),
			"lastErrorKey":          z.LastErrorKey,
			"nameservers":           string(nameservers),
			"remoteCreatedAt":       dbFormatTimePtr(z.RemoteCreatedAt),
			"registeredAt":          dbFormatTimePtr(z.Registration.RegisteredAt),
			"expiresAt":             dbFormatTimePtr(z.Registration.ExpiresAt),
			"registrationSource":    z.Registration.Source,
			"registrationCheckedAt": dbFormatTimePtr(z.Registration.CheckedAt),
			"registrationLocked":    dbBoolInt(z.Registration.Locked),
			"reminderEnabled":       dbBoolInt(z.ReminderEnabled),
			"reminderDays":          z.ReminderDays,
			"remark":                z.Remark,
			"managedAt":             dbFormatTime(z.ManagedAt),
			"version":               z.Version,
			"createdAt":             dbFormatTime(z.CreatedAt),
			"updatedAt":             dbFormatTime(z.UpdatedAt),
		}).WithContext(ctx).Execute()
	return err
}

// UpdateZone persists mutable zone metadata (registration, reminder settings, remark, state).
func (r *DnsRepository) UpdateZone(ctx context.Context, z *DnsZone) error {
	nameservers, _ := json.Marshal(z.Nameservers)
	_, err := r.builder().NewQuery(`UPDATE qdns_zone SET name = {:name}, state = {:state}, record_count = {:recordCount}, snapshot_version = {:snapshotVersion}, last_sync_at = {:lastSyncAt}, last_error_key = {:lastErrorKey}, nameservers = {:nameservers}, remote_created_at = {:remoteCreatedAt}, registered_at = {:registeredAt}, expires_at = {:expiresAt}, registration_source = {:registrationSource}, registration_checked_at = {:registrationCheckedAt}, registration_locked = {:registrationLocked}, reminder_enabled = {:reminderEnabled}, reminder_days = {:reminderDays}, remark = {:remark}, version = {:version}, updated_at = {:updatedAt} WHERE id = {:id}`).
		Bind(dbx.Params{
			"id":                    z.ID,
			"name":                  z.Name,
			"state":                 z.State,
			"recordCount":           z.RecordCount,
			"snapshotVersion":       z.SnapshotVersion,
			"lastSyncAt":            dbFormatTimePtr(z.LastSyncAt),
			"lastErrorKey":          z.LastErrorKey,
			"nameservers":           string(nameservers),
			"remoteCreatedAt":       dbFormatTimePtr(z.RemoteCreatedAt),
			"registeredAt":          dbFormatTimePtr(z.Registration.RegisteredAt),
			"expiresAt":             dbFormatTimePtr(z.Registration.ExpiresAt),
			"registrationSource":    z.Registration.Source,
			"registrationCheckedAt": dbFormatTimePtr(z.Registration.CheckedAt),
			"registrationLocked":    dbBoolInt(z.Registration.Locked),
			"reminderEnabled":       dbBoolInt(z.ReminderEnabled),
			"reminderDays":          z.ReminderDays,
			"remark":                z.Remark,
			"version":               z.Version,
			"updatedAt":             dbFormatTime(z.UpdatedAt),
		}).WithContext(ctx).Execute()
	return err
}

// ZoneRegistrationUpdate describes a background registration refresh write.
type ZoneRegistrationUpdate struct {
	Registration   RegistrationInfo
	UpdatedAt      time.Time
	PreserveManual bool
	// ReplaceDates clears stored dates that are absent from Registration
	// instead of keeping them, used when the date source/scope changes.
	ReplaceDates bool
}

// UpdateZoneRegistration updates only registration fields and bumps the zone
// version so background refresh jobs cannot overwrite concurrent edits.
// Empty dates in Registration leave the existing database values intact so
// partial registry responses never erase known registration dates, unless
// ReplaceDates is set. When PreserveManual is true, rows that are locked or
// manually maintained are left untouched and updated reports false.
func (r *DnsRepository) UpdateZoneRegistration(ctx context.Context, zoneID string, update ZoneRegistrationUpdate) (updated bool, err error) {
	where := `id = {:id} AND registration_locked = 0`
	if update.PreserveManual {
		where += ` AND registration_source != 'manual'`
	}
	reg := update.Registration
	res, err := r.builder().NewQuery(`UPDATE qdns_zone SET registered_at = CASE WHEN {:registeredAt} != '' THEN {:registeredAt} WHEN {:replaceDates} = 1 THEN '' ELSE registered_at END, expires_at = CASE WHEN {:expiresAt} != '' THEN {:expiresAt} WHEN {:replaceDates} = 1 THEN '' ELSE expires_at END, registration_source = {:registrationSource}, registration_checked_at = {:registrationCheckedAt}, version = version + 1, updated_at = {:updatedAt} WHERE ` + where).
		Bind(dbx.Params{
			"id":                    zoneID,
			"registeredAt":          dbFormatTimePtr(reg.RegisteredAt),
			"expiresAt":             dbFormatTimePtr(reg.ExpiresAt),
			"registrationSource":    reg.Source,
			"registrationCheckedAt": dbFormatTimePtr(reg.CheckedAt),
			"replaceDates":          dbBoolInt(update.ReplaceDates),
			"updatedAt":             dbFormatTime(update.UpdatedAt),
		}).WithContext(ctx).Execute()
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *DnsRepository) DeleteZone(ctx context.Context, id string) error {
	if _, err := r.builder().NewQuery(`DELETE FROM qdns_record WHERE zone_id = {:id}`).Bind(dbx.Params{"id": id}).WithContext(ctx).Execute(); err != nil {
		return err
	}
	_, err := r.builder().NewQuery(`DELETE FROM qdns_zone WHERE id = {:id}`).Bind(dbx.Params{"id": id}).WithContext(ctx).Execute()
	return err
}

// --- records ---

const recordColumns = `id, zone_id, external_id, name, fqdn, type, value, ttl, priority, weight, port, line_id, line_name, enabled, proxied, proxiable, remark, read_only, read_only_reason, fingerprint, version, observed_at`

func scanRecord(sc rowScanner) (*DnsRecord, error) {
	var rec DnsRecord
	var priority, weight, port, proxied sql.NullInt64
	var enabled, proxiable, readOnly int
	var observedAt sql.NullString
	if err := sc.Scan(
		&rec.ID, &rec.ZoneID, &rec.ExternalID, &rec.Name, &rec.FQDN, &rec.Type, &rec.Value,
		&rec.TTL, &priority, &weight, &port, &rec.LineID, &rec.LineName, &enabled,
		&proxied, &proxiable, &rec.Remark, &readOnly, &rec.ReadOnlyReason, &rec.Fingerprint,
		&rec.Version, &observedAt,
	); err != nil {
		return nil, err
	}
	rec.Priority = dbNullInt(priority)
	rec.Weight = dbNullInt(weight)
	rec.Port = dbNullInt(port)
	rec.Enabled = enabled != 0
	rec.Proxied = dbNullBool(proxied)
	rec.Proxiable = proxiable != 0
	rec.ReadOnly = readOnly != 0
	if t := dbNullTime(observedAt); t != nil {
		rec.ObservedAt = *t
	}
	return &rec, nil
}

func (r *DnsRepository) ListRecordsByZone(ctx context.Context, zoneID string) ([]DnsRecord, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + recordColumns + ` FROM qdns_record WHERE zone_id = {:zoneId} ORDER BY name ASC, type ASC, id ASC`).
		Bind(dbx.Params{"zoneId": zoneID}).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DnsRecord{}
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rec)
	}
	return out, rows.Err()
}

func (r *DnsRepository) GetRecord(ctx context.Context, zoneID, recordID string) (*DnsRecord, error) {
	rows, err := r.builder().NewQuery(`SELECT ` + recordColumns + ` FROM qdns_record WHERE zone_id = {:zoneId} AND id = {:id}`).
		Bind(dbx.Params{"zoneId": zoneID, "id": recordID}).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, NotFound("解析记录不存在")
	}
	rec, err := scanRecord(rows)
	if err != nil {
		return nil, err
	}
	return rec, rows.Err()
}

func (r *DnsRepository) insertRecord(ctx context.Context, rec *DnsRecord) error {
	_, err := r.builder().NewQuery(`INSERT INTO qdns_record (` + recordColumns + `) VALUES ({:id}, {:zoneId}, {:externalId}, {:name}, {:fqdn}, {:type}, {:value}, {:ttl}, {:priority}, {:weight}, {:port}, {:lineId}, {:lineName}, {:enabled}, {:proxied}, {:proxiable}, {:remark}, {:readOnly}, {:readOnlyReason}, {:fingerprint}, {:version}, {:observedAt})`).
		Bind(dbx.Params{
			"id":             rec.ID,
			"zoneId":         rec.ZoneID,
			"externalId":     rec.ExternalID,
			"name":           rec.Name,
			"fqdn":           rec.FQDN,
			"type":           rec.Type,
			"value":          rec.Value,
			"ttl":            rec.TTL,
			"priority":       dbIntPtr(rec.Priority),
			"weight":         dbIntPtr(rec.Weight),
			"port":           dbIntPtr(rec.Port),
			"lineId":         rec.LineID,
			"lineName":       rec.LineName,
			"enabled":        dbBoolInt(rec.Enabled),
			"proxied":        dbBoolPtr(rec.Proxied),
			"proxiable":      dbBoolInt(rec.Proxiable),
			"remark":         rec.Remark,
			"readOnly":       dbBoolInt(rec.ReadOnly),
			"readOnlyReason": rec.ReadOnlyReason,
			"fingerprint":    rec.Fingerprint,
			"version":        rec.Version,
			"observedAt":     dbFormatTime(rec.ObservedAt),
		}).WithContext(ctx).Execute()
	return err
}

func (r *DnsRepository) updateRecord(ctx context.Context, rec *DnsRecord) error {
	_, err := r.builder().NewQuery(`UPDATE qdns_record SET external_id = {:externalId}, name = {:name}, fqdn = {:fqdn}, type = {:type}, value = {:value}, ttl = {:ttl}, priority = {:priority}, weight = {:weight}, port = {:port}, line_id = {:lineId}, line_name = {:lineName}, enabled = {:enabled}, proxied = {:proxied}, proxiable = {:proxiable}, remark = {:remark}, read_only = {:readOnly}, read_only_reason = {:readOnlyReason}, fingerprint = {:fingerprint}, version = {:version}, observed_at = {:observedAt} WHERE id = {:id} AND zone_id = {:zoneId}`).
		Bind(dbx.Params{
			"id":             rec.ID,
			"zoneId":         rec.ZoneID,
			"externalId":     rec.ExternalID,
			"name":           rec.Name,
			"fqdn":           rec.FQDN,
			"type":           rec.Type,
			"value":          rec.Value,
			"ttl":            rec.TTL,
			"priority":       dbIntPtr(rec.Priority),
			"weight":         dbIntPtr(rec.Weight),
			"port":           dbIntPtr(rec.Port),
			"lineId":         rec.LineID,
			"lineName":       rec.LineName,
			"enabled":        dbBoolInt(rec.Enabled),
			"proxied":        dbBoolPtr(rec.Proxied),
			"proxiable":      dbBoolInt(rec.Proxiable),
			"remark":         rec.Remark,
			"readOnly":       dbBoolInt(rec.ReadOnly),
			"readOnlyReason": rec.ReadOnlyReason,
			"fingerprint":    rec.Fingerprint,
			"version":        rec.Version,
			"observedAt":     dbFormatTime(rec.ObservedAt),
		}).WithContext(ctx).Execute()
	return err
}

func (r *DnsRepository) DeleteRecord(ctx context.Context, zoneID, recordID string) error {
	_, err := r.builder().NewQuery(`DELETE FROM qdns_record WHERE zone_id = {:zoneId} AND id = {:id}`).
		Bind(dbx.Params{"zoneId": zoneID, "id": recordID}).WithContext(ctx).Execute()
	return err
}

// ReplaceZoneSnapshot atomically swaps the synced records for a zone and updates zone sync status.
func (r *DnsRepository) ReplaceZoneSnapshot(ctx context.Context, zoneID string, records []DnsRecord, syncedAt time.Time, state, errKey string, snapshotVersion int) error {
	return app.GetApp().RunInTransaction(func(txApp core.App) error {
		tx := NewDnsRepositoryWithDB(txApp.DB())
		if _, err := tx.builder().NewQuery(`DELETE FROM qdns_record WHERE zone_id = {:zoneId}`).Bind(dbx.Params{"zoneId": zoneID}).WithContext(ctx).Execute(); err != nil {
			return err
		}
		for i := range records {
			if err := tx.insertRecord(ctx, &records[i]); err != nil {
				return err
			}
		}
		_, err := tx.builder().NewQuery(`UPDATE qdns_zone SET state = {:state}, record_count = {:count}, snapshot_version = {:snapshotVersion}, last_sync_at = {:syncedAt}, last_error_key = {:errKey}, updated_at = {:syncedAt} WHERE id = {:id}`).
			Bind(dbx.Params{
				"id":              zoneID,
				"state":           state,
				"count":           len(records),
				"snapshotVersion": snapshotVersion,
				"syncedAt":        dbFormatTime(syncedAt),
				"errKey":          errKey,
			}).WithContext(ctx).Execute()
		return err
	})
}

// UpdateZoneSyncFailure marks a zone as having a failed or delayed sync without discarding the last good snapshot.
func (r *DnsRepository) UpdateZoneSyncFailure(ctx context.Context, zoneID, state, errKey string, at time.Time) error {
	if state != "sync_error" && state != "sync_warning" {
		state = "sync_error"
	}
	_, err := r.builder().NewQuery(`UPDATE qdns_zone SET state = {:state}, last_error_key = {:errKey}, updated_at = {:at} WHERE id = {:id}`).
		Bind(dbx.Params{"id": zoneID, "state": state, "errKey": errKey, "at": dbFormatTime(at)}).WithContext(ctx).Execute()
	return err
}

// --- audit ---

func (r *DnsRepository) InsertAudit(ctx context.Context, log *DnsAuditLog) error {
	_, err := r.builder().NewQuery(`INSERT INTO qdns_audit (id, occurred_at, actor_type, actor_id, actor_label, action, source, account_id, zone_id, zone_name, record_id, record_name, record_type, record_value, result, error_key, error_message, detail, request_id) VALUES ({:id}, {:occurredAt}, {:actorType}, {:actorId}, {:actorLabel}, {:action}, {:source}, {:accountId}, {:zoneId}, {:zoneName}, {:recordId}, {:recordName}, {:recordType}, {:recordValue}, {:result}, {:errorKey}, {:errorMessage}, {:detail}, {:requestId})`).
		Bind(dbx.Params{
			"id":           log.ID,
			"occurredAt":   dbFormatTime(log.OccurredAt),
			"actorType":    log.ActorType,
			"actorId":      log.ActorID,
			"actorLabel":   log.ActorLabel,
			"action":       log.Action,
			"source":       log.Source,
			"accountId":    log.AccountID,
			"zoneId":       log.ZoneID,
			"zoneName":     log.ZoneName,
			"recordId":     log.RecordID,
			"recordName":   log.RecordName,
			"recordType":   log.RecordType,
			"recordValue":  log.RecordValue,
			"result":       log.Result,
			"errorKey":     log.ErrorKey,
			"errorMessage": log.ErrorMessage,
			"detail":       log.Detail,
			"requestId":    log.RequestID,
		}).WithContext(ctx).Execute()
	return err
}

func (r *DnsRepository) ListAudit(ctx context.Context, filter AuditFilter) ([]DnsAuditLog, int, error) {
	conds := []string{"1 = 1"}
	params := dbx.Params{}
	if filter.ZoneID != "" {
		conds = append(conds, "zone_id = {:zoneId}")
		params["zoneId"] = filter.ZoneID
	}
	if filter.Action != "" {
		conds = append(conds, "action = {:action}")
		params["action"] = filter.Action
	}
	if filter.Result != "" {
		conds = append(conds, "result = {:result}")
		params["result"] = filter.Result
	}
	if filter.Keyword != "" {
		conds = append(conds, "(zone_name LIKE {:kw} OR record_name LIKE {:kw} OR record_value LIKE {:kw} OR detail LIKE {:kw} OR action LIKE {:kw})")
		params["kw"] = "%" + strings.ReplaceAll(strings.ReplaceAll(filter.Keyword, "%", ""), "_", "") + "%"
	}
	if filter.From != "" {
		conds = append(conds, "occurred_at >= {:from}")
		params["from"] = filter.From
	}
	if filter.To != "" {
		conds = append(conds, "occurred_at <= {:to}")
		params["to"] = filter.To
	}
	where := strings.Join(conds, " AND ")
	var total int
	if err := r.builder().NewQuery(`SELECT COUNT(*) FROM qdns_audit WHERE ` + where).Bind(params).WithContext(ctx).Row(&total); err != nil {
		return nil, 0, err
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	perPage := filter.PerPage
	if perPage <= 0 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	params["limit"] = perPage
	params["offset"] = (page - 1) * perPage
	rows, err := r.builder().NewQuery(`SELECT id, occurred_at, actor_type, actor_id, actor_label, action, source, account_id, zone_id, zone_name, record_id, record_name, record_type, record_value, result, error_key, error_message, detail, request_id FROM qdns_audit WHERE ` + where + ` ORDER BY occurred_at DESC, id DESC LIMIT {:limit} OFFSET {:offset}`).
		Bind(params).WithContext(ctx).Rows()
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []DnsAuditLog{}
	for rows.Next() {
		var log DnsAuditLog
		var occurredAt sql.NullString
		if err := rows.Scan(&log.ID, &occurredAt, &log.ActorType, &log.ActorID, &log.ActorLabel, &log.Action, &log.Source, &log.AccountID, &log.ZoneID, &log.ZoneName, &log.RecordID, &log.RecordName, &log.RecordType, &log.RecordValue, &log.Result, &log.ErrorKey, &log.ErrorMessage, &log.Detail, &log.RequestID); err != nil {
			return nil, 0, err
		}
		if t := dbNullTime(occurredAt); t != nil {
			log.OccurredAt = *t
		}
		out = append(out, log)
	}
	return out, total, rows.Err()
}

type AuditFilter struct {
	ZoneID  string
	Action  string
	Result  string
	Keyword string
	From    string
	To      string
	Page    int
	PerPage int
}

// --- notifications ---

func (r *DnsRepository) HasNotification(ctx context.Context, dedupeKey string) (bool, error) {
	var count int
	err := r.builder().NewQuery(`SELECT COUNT(*) FROM qdns_notification WHERE dedupe_key = {:key}`).
		Bind(dbx.Params{"key": dedupeKey}).WithContext(ctx).Row(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return count > 0, err
}

func (r *DnsRepository) InsertNotification(ctx context.Context, id, zoneID, eventType string, thresholdDays int, dedupeKey, channel, result, errMessage string, sentAt time.Time) error {
	_, err := r.builder().NewQuery(`INSERT INTO qdns_notification (id, zone_id, event_type, threshold_days, dedupe_key, channel, result, error_message, sent_at) VALUES ({:id}, {:zoneId}, {:eventType}, {:thresholdDays}, {:dedupeKey}, {:channel}, {:result}, {:errorMessage}, {:sentAt})`).
		Bind(dbx.Params{
			"id":            id,
			"zoneId":        zoneID,
			"eventType":     eventType,
			"thresholdDays": thresholdDays,
			"dedupeKey":     dedupeKey,
			"channel":       channel,
			"result":        result,
			"errorMessage":  errMessage,
			"sentAt":        dbFormatTime(sentAt),
		}).WithContext(ctx).Execute()
	return err
}

// --- settings ---

func DefaultDnsSettings() DnsSettings {
	return DnsSettings{
		ReminderEnabled:       true,
		ThresholdDays:         []int{30, 14, 7, 3, 1, 0},
		NotificationAccessIDs: []string{},
		Version:               1,
	}
}

func (r *DnsRepository) GetSettings(ctx context.Context) (*DnsSettings, error) {
	rows, err := r.builder().NewQuery(`SELECT content, version FROM qdns_settings WHERE id = 'global'`).WithContext(ctx).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		settings := DefaultDnsSettings()
		return &settings, nil
	}
	var content string
	var version int
	if err := rows.Scan(&content, &version); err != nil {
		return nil, err
	}
	settings := DefaultDnsSettings()
	if err := json.Unmarshal([]byte(content), &settings); err != nil {
		return &settings, nil
	}
	settings.Version = version
	if settings.ThresholdDays == nil {
		settings.ThresholdDays = []int{30, 14, 7, 3, 1, 0}
	}
	if settings.NotificationAccessIDs == nil {
		settings.NotificationAccessIDs = []string{}
	}
	return &settings, nil
}

func (r *DnsRepository) SaveSettings(ctx context.Context, settings *DnsSettings, now time.Time) error {
	content, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	_, err = r.builder().NewQuery(`INSERT INTO qdns_settings (id, content, version, updated_at) VALUES ('global', {:content}, {:version}, {:updatedAt}) ON CONFLICT(id) DO UPDATE SET content = {:content}, version = {:version}, updated_at = {:updatedAt}`).
		Bind(dbx.Params{
			"content":   string(content),
			"version":   settings.Version,
			"updatedAt": dbFormatTime(now),
		}).WithContext(ctx).Execute()
	return err
}
