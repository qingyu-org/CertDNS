package dns

import (
	"errors"
	"fmt"
)

// APIError is a structured error returned by the DNS API.
type APIError struct {
	Status    int
	Key       string
	Message   string
	FieldErrs map[string]string
	Details   map[string]any
	Retryable bool
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func NewAPIError(status int, key, message string) *APIError {
	return &APIError{Status: status, Key: key, Message: message}
}

func InvalidRequest(message string) *APIError {
	return &APIError{Status: 400, Key: "DNS_INVALID_REQUEST", Message: message}
}

func InvalidField(field, message string) *APIError {
	return &APIError{
		Status:    400,
		Key:       "DNS_INVALID_REQUEST",
		Message:   message,
		FieldErrs: map[string]string{field: message},
	}
}

func NotFound(message string) *APIError {
	if message == "" {
		message = "资源不存在"
	}
	return &APIError{Status: 404, Key: "DNS_RESOURCE_NOT_FOUND", Message: message}
}

func Conflict(key, message string) *APIError {
	return &APIError{Status: 409, Key: key, Message: message}
}

func Unsupported(message string) *APIError {
	if message == "" {
		message = "当前服务商不支持该操作"
	}
	return &APIError{Status: 422, Key: "DNS_UNSUPPORTED_CAPABILITY", Message: message}
}

// ProviderError is an error returned by a DNS provider adapter. Messages are
// sanitized before being sent to clients.
type ProviderError struct {
	Key        string
	Message    string
	HTTPStatus int
	Retryable  bool
	RequestID  string
	Cause      error
}

func (e *ProviderError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Key
}

func (e *ProviderError) Unwrap() error { return e.Cause }

func newProviderError(key, message string, status int, retryable bool) *ProviderError {
	return &ProviderError{Key: key, Message: message, HTTPStatus: status, Retryable: retryable}
}

// incompletePaginationError is returned when a provider keeps paging past the
// adapter's safety cap. Callers must fail rather than return a truncated list,
// because a truncated record list would make zone sync remove unseen records.
func incompletePaginationError(resource string) error {
	return newProviderError("DNS_PROVIDER_UNAVAILABLE", "服务商返回的"+resource+"超过单次分页拉取上限，已中止以避免结果不完整", 502, false)
}

func asProviderError(err error) (*ProviderError, bool) {
	if err == nil {
		return nil, false
	}
	var pe *ProviderError
	if errors.As(err, &pe) {
		return pe, true
	}
	return nil, false
}

func toAPIError(err error) *APIError {
	if err == nil {
		return nil
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae
	}
	var pe *ProviderError
	if errors.As(err, &pe) {
		status := pe.HTTPStatus
		if status == 0 {
			switch pe.Key {
			case "DNS_RATE_LIMITED":
				status = 429
			case "DNS_PROVIDER_TIMEOUT":
				status = 504
			case "DNS_PROVIDER_UNAVAILABLE":
				status = 502
			case "DNS_UNSUPPORTED_CAPABILITY":
				status = 422
			case "DNS_PROVIDER_CREDENTIALS_INVALID", "DNS_PROVIDER_PERMISSION", "DNS_PROVIDER_VALIDATION":
				status = 422
			default:
				status = 502
			}
		}
		msg := pe.Message
		if msg == "" {
			msg = providerErrorDefaultMessage(pe.Key)
		}
		return &APIError{
			Status:    status,
			Key:       pe.Key,
			Message:   msg,
			Retryable: pe.Retryable,
			Details:   map[string]any{},
		}
	}
	return &APIError{Status: 500, Key: "DNS_INTERNAL_ERROR", Message: "服务器内部错误"}
}

func providerErrorDefaultMessage(key string) string {
	switch key {
	case "DNS_PROVIDER_CREDENTIALS_INVALID":
		return "服务商授权凭证无效或不完整"
	case "DNS_PROVIDER_PERMISSION":
		return "服务商授权缺少所需权限"
	case "DNS_PROVIDER_VALIDATION":
		return "服务商拒绝了请求参数"
	case "DNS_RATE_LIMITED":
		return "服务商请求过于频繁，请稍后重试"
	case "DNS_PROVIDER_UNAVAILABLE":
		return "服务商暂时不可用，请稍后重试"
	case "DNS_PROVIDER_TIMEOUT":
		return "服务商响应超时，请稍后重试"
	case "DNS_PROVIDER_NOT_FOUND":
		return "服务商中未找到该资源"
	case "DNS_UNSUPPORTED_CAPABILITY":
		return "当前服务商不支持该操作"
	default:
		return "服务商请求失败"
	}
}

// wrapError attaches context while preserving errors.As matching.
func wrapError(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf(format+": %w", append(args, err)...)
}
