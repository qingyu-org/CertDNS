package dns

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"

	"qingyu-certdns/internal/app"
)

type apiEnvelope struct {
	Code  int          `json:"code"`
	Msg   string       `json:"msg"`
	Data  any          `json:"data"`
	Error *apiErrorOut `json:"error,omitempty"`
}

type apiErrorOut struct {
	Key       string            `json:"key"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	Details   map[string]any    `json:"details,omitempty"`
	Retryable bool              `json:"retryable,omitempty"`
	RequestID string            `json:"requestId,omitempty"`
}

// DnsHandler exposes the DNS management REST API.
type DnsHandler struct {
	service *DnsService
}

// NewDnsHandler registers /api/dns/v1 routes on the given router group.
func NewDnsHandler(router *router.RouterGroup[*core.RequestEvent], service *DnsService) {
	h := &DnsHandler{service: service}
	group := router.Group("/dns/v1")
	group.GET("/providers", h.providers)
	group.GET("/accounts", h.accounts)
	group.GET("/notification-accounts", h.notificationAccounts)
	group.GET("/summary", h.summary)
	group.GET("/settings", h.getSettings)
	group.PATCH("/settings", h.updateSettings)
	group.GET("/audit", h.listAudit)
	group.POST("/discover", h.discover)
	group.POST("/zones/manage", h.manageZones)
	group.POST("/zones/unmanage", h.unmanageZones)
	group.POST("/zones/sync", h.syncZones)
	group.GET("/zones", h.listZones)
	group.GET("/zones/{zoneId}", h.getZone)
	group.PATCH("/zones/{zoneId}", h.updateZone)
	group.POST("/zones/{zoneId}/sync", h.syncZone)
	group.POST("/zones/{zoneId}/refresh-rdap", h.refreshRDAP)
	group.GET("/zones/{zoneId}/capabilities", h.zoneCapabilities)
	group.GET("/zones/{zoneId}/lines", h.zoneLines)
	group.GET("/zones/{zoneId}/records", h.listRecords)
	group.POST("/zones/{zoneId}/records", h.createRecord)
	group.PATCH("/zones/{zoneId}/records/{recordId}", h.updateRecord)
	group.DELETE("/zones/{zoneId}/records/{recordId}", h.deleteRecord)
	group.POST("/zones/{zoneId}/records/{recordId}/state", h.setRecordState)
	group.POST("/zones/{zoneId}/record-batches", h.batchRecords)
	group.GET("/zones/{zoneId}/audit", h.listZoneAudit)
	group.GET("/zones/{zoneId}/certificates", h.listZoneCertificates)
	group.POST("/maintenance/run", h.runMaintenance)
}

func actorFromRequest(e *core.RequestEvent) Actor {
	if e.Auth != nil {
		label := strings.TrimSpace(e.Auth.GetString("email"))
		if label == "" {
			label = e.Auth.Id
		}
		return Actor{Type: "superuser", ID: e.Auth.Id, Label: label}
	}
	return Actor{Type: "system", ID: "api", Label: "API"}
}

func requestIDFrom(e *core.RequestEvent) string {
	if v := strings.TrimSpace(e.Request.Header.Get("X-Request-Id")); v != "" && len(v) <= 64 {
		return v
	}
	return NewDnsID("req")
}

func respondOK(e *core.RequestEvent, data any) error {
	return e.JSON(http.StatusOK, apiEnvelope{Code: 0, Msg: "success", Data: data})
}

func respondError(e *core.RequestEvent, err error, requestID string) error {
	apiErr := toAPIError(err)
	if apiErr == nil {
		apiErr = &APIError{Status: 500, Key: "DNS_INTERNAL_ERROR", Message: "服务器内部错误"}
	}
	if apiErr.Status >= 500 || apiErr.Key == "DNS_INTERNAL_ERROR" {
		app.GetLogger().Error("dns api request failed", "key", apiErr.Key, "requestId", requestID, "error", err)
	}
	e.Response.Header().Set("X-Request-Id", requestID)
	out := apiEnvelope{
		Code: apiErr.Status,
		Msg:  apiErr.Message,
		Data: nil,
		Error: &apiErrorOut{
			Key:       apiErr.Key,
			Message:   apiErr.Message,
			Fields:    apiErr.FieldErrs,
			Details:   apiErr.Details,
			Retryable: apiErr.Retryable,
			RequestID: requestID,
		},
	}
	return e.JSON(apiErr.Status, out)
}

func bindJSON(e *core.RequestEvent, dst any) error {
	if e.Request.Body == nil {
		return InvalidRequest("请求体不能为空")
	}
	dec := json.NewDecoder(io.LimitReader(e.Request.Body, 2<<20))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return InvalidRequest("请求参数格式不正确")
	}
	return nil
}

func bindOptionalJSON(e *core.RequestEvent, dst any) error {
	if e.Request.Body == nil || e.Request.ContentLength == 0 {
		return nil
	}
	dec := json.NewDecoder(io.LimitReader(e.Request.Body, 2<<20))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return InvalidRequest("请求参数格式不正确")
	}
	return nil
}

func queryValues(e *core.RequestEvent) url.Values {
	return e.Request.URL.Query()
}

func queryInt(q url.Values, key string, def int) int {
	raw := strings.TrimSpace(q.Get(key))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return v
}

func normalizeAuditTime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if t, ok := parseTimeFlexible(raw); ok {
		return dbFormatTime(t)
	}
	return raw
}

func (h *DnsHandler) providers(e *core.RequestEvent) error {
	return respondOK(e, map[string]any{"providers": h.service.Providers()})
}

func (h *DnsHandler) accounts(e *core.RequestEvent) error {
	items, err := h.service.ListAccounts(e.Request.Context())
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, map[string]any{"accounts": items})
}

func (h *DnsHandler) notificationAccounts(e *core.RequestEvent) error {
	items, err := h.service.NotificationAccounts(e.Request.Context())
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, map[string]any{"accounts": items})
}

func (h *DnsHandler) summary(e *core.RequestEvent) error {
	res, err := h.service.Summary(e.Request.Context())
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, res)
}

func (h *DnsHandler) getSettings(e *core.RequestEvent) error {
	res, err := h.service.Settings(e.Request.Context())
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, res)
}

func (h *DnsHandler) updateSettings(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req UpdateSettingsRequest
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	res, err := h.service.UpdateSettings(e.Request.Context(), actorFromRequest(e), req)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) listAudit(e *core.RequestEvent) error {
	q := queryValues(e)
	filter := AuditFilter{
		ZoneID:  strings.TrimSpace(q.Get("zoneId")),
		Action:  strings.TrimSpace(q.Get("action")),
		Result:  strings.TrimSpace(q.Get("result")),
		Keyword: strings.TrimSpace(q.Get("keyword")),
		From:    normalizeAuditTime(q.Get("from")),
		To:      normalizeAuditTime(q.Get("to")),
		Page:    queryInt(q, "page", 1),
		PerPage: queryInt(q, "perPage", 20),
	}
	res, err := h.service.ListAudit(e.Request.Context(), filter)
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, res)
}

func (h *DnsHandler) discover(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req struct {
		AccessID string `json:"accessId"`
	}
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	res, err := h.service.Discover(e.Request.Context(), req.AccessID)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) manageZones(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req ManageZonesRequest
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	res, err := h.service.ManageZones(e.Request.Context(), actorFromRequest(e), req)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) unmanageZones(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req struct {
		ZoneIDs []string `json:"zoneIds"`
	}
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	res, err := h.service.UnmanageZones(e.Request.Context(), actorFromRequest(e), req.ZoneIDs)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) syncZones(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req struct {
		ZoneIDs []string `json:"zoneIds"`
	}
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	res, err := h.service.SyncZones(e.Request.Context(), actorFromRequest(e), req.ZoneIDs)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) listZones(e *core.RequestEvent) error {
	q := queryValues(e)
	filter := ZoneListFilter{
		Keyword:     strings.TrimSpace(q.Get("keyword")),
		AccountID:   strings.TrimSpace(q.Get("accountId")),
		ProviderKey: strings.TrimSpace(q.Get("providerKey")),
		State:       strings.TrimSpace(q.Get("state")),
		Expiry:      strings.TrimSpace(q.Get("expiry")),
		Page:        queryInt(q, "page", 1),
		PerPage:     queryInt(q, "perPage", 20),
		SortBy:      strings.TrimSpace(q.Get("sortBy")),
		SortOrder:   strings.TrimSpace(q.Get("sortOrder")),
	}
	res, err := h.service.ListZones(e.Request.Context(), filter)
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, res)
}

func (h *DnsHandler) getZone(e *core.RequestEvent) error {
	res, err := h.service.GetZone(e.Request.Context(), e.Request.PathValue("zoneId"))
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, res)
}

func (h *DnsHandler) updateZone(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req UpdateZoneRequest
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	res, err := h.service.UpdateZone(e.Request.Context(), actorFromRequest(e), e.Request.PathValue("zoneId"), req)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) syncZone(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	res, err := h.service.SyncZones(e.Request.Context(), actorFromRequest(e), []string{e.Request.PathValue("zoneId")})
	if err != nil {
		return respondError(e, err, reqID)
	}
	if len(res.Items) == 1 && !res.Items[0].Success {
		return respondError(e, &APIError{Status: 502, Key: res.Items[0].ErrorKey, Message: res.Items[0].Message, Retryable: res.Items[0].Retryable}, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) refreshRDAP(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	res, err := h.service.RefreshRDAP(e.Request.Context(), actorFromRequest(e), e.Request.PathValue("zoneId"))
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) zoneCapabilities(e *core.RequestEvent) error {
	res, err := h.service.ZoneCapabilities(e.Request.Context(), e.Request.PathValue("zoneId"))
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, res)
}

func (h *DnsHandler) zoneLines(e *core.RequestEvent) error {
	lines, err := h.service.ZoneLines(e.Request.Context(), e.Request.PathValue("zoneId"))
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, &ZoneLinesResponse{Lines: lines})
}

func (h *DnsHandler) listRecords(e *core.RequestEvent) error {
	q := queryValues(e)
	filter := RecordListFilter{
		Keyword:   strings.TrimSpace(q.Get("keyword")),
		Type:      strings.TrimSpace(q.Get("type")),
		LineID:    strings.TrimSpace(q.Get("lineId")),
		Status:    strings.TrimSpace(q.Get("status")),
		ReadOnly:  strings.TrimSpace(q.Get("readOnly")),
		Page:      queryInt(q, "page", 1),
		PerPage:   queryInt(q, "perPage", 20),
		SortBy:    strings.TrimSpace(q.Get("sortBy")),
		SortOrder: strings.TrimSpace(q.Get("sortOrder")),
	}
	res, err := h.service.ListRecords(e.Request.Context(), e.Request.PathValue("zoneId"), filter)
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, res)
}

func (h *DnsHandler) createRecord(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var input RecordInput
	if err := bindJSON(e, &input); err != nil {
		return respondError(e, err, reqID)
	}
	rec, err := h.service.CreateRecord(e.Request.Context(), actorFromRequest(e), e.Request.PathValue("zoneId"), input)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, rec)
}

func (h *DnsHandler) updateRecord(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req UpdateRecordRequest
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	rec, err := h.service.UpdateRecord(e.Request.Context(), actorFromRequest(e), e.Request.PathValue("zoneId"), e.Request.PathValue("recordId"), req)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, rec)
}

func (h *DnsHandler) deleteRecord(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req struct {
		ExpectedFingerprint string `json:"expectedFingerprint"`
	}
	if err := bindOptionalJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	if req.ExpectedFingerprint == "" {
		req.ExpectedFingerprint = strings.TrimSpace(queryValues(e).Get("expectedFingerprint"))
	}
	warning, err := h.service.DeleteRecord(e.Request.Context(), actorFromRequest(e), e.Request.PathValue("zoneId"), e.Request.PathValue("recordId"), req.ExpectedFingerprint, reqID)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, struct {
		Deleted     bool         `json:"deleted"`
		SyncWarning *SyncWarning `json:"syncWarning,omitempty"`
	}{Deleted: true, SyncWarning: warning})
}

func (h *DnsHandler) setRecordState(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req struct {
		Enabled             *bool  `json:"enabled"`
		ExpectedFingerprint string `json:"expectedFingerprint"`
	}
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	if req.Enabled == nil {
		return respondError(e, InvalidField("enabled", "缺少启用状态"), reqID)
	}
	rec, err := h.service.SetRecordEnabled(e.Request.Context(), actorFromRequest(e), e.Request.PathValue("zoneId"), e.Request.PathValue("recordId"), *req.Enabled, req.ExpectedFingerprint, reqID)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, rec)
}

func (h *DnsHandler) batchRecords(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	var req BatchRecordsRequest
	if err := bindJSON(e, &req); err != nil {
		return respondError(e, err, reqID)
	}
	res, err := h.service.BatchRecords(e.Request.Context(), actorFromRequest(e), e.Request.PathValue("zoneId"), req)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}

func (h *DnsHandler) listZoneAudit(e *core.RequestEvent) error {
	q := queryValues(e)
	filter := AuditFilter{
		ZoneID:  e.Request.PathValue("zoneId"),
		Action:  strings.TrimSpace(q.Get("action")),
		Result:  strings.TrimSpace(q.Get("result")),
		Keyword: strings.TrimSpace(q.Get("keyword")),
		From:    normalizeAuditTime(q.Get("from")),
		To:      normalizeAuditTime(q.Get("to")),
		Page:    queryInt(q, "page", 1),
		PerPage: queryInt(q, "perPage", 20),
	}
	res, err := h.service.ListAudit(e.Request.Context(), filter)
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, res)
}

func (h *DnsHandler) listZoneCertificates(e *core.RequestEvent) error {
	res, err := h.service.ListZoneCertificates(e.Request.Context(), e.Request.PathValue("zoneId"))
	if err != nil {
		return respondError(e, err, requestIDFrom(e))
	}
	return respondOK(e, map[string]any{"certificates": res})
}

func (h *DnsHandler) runMaintenance(e *core.RequestEvent) error {
	reqID := requestIDFrom(e)
	ctx, cancel := context.WithTimeout(e.Request.Context(), 10*time.Minute)
	defer cancel()
	res, err := h.service.RunMaintenance(ctx)
	if err != nil {
		return respondError(e, err, reqID)
	}
	return respondOK(e, res)
}
