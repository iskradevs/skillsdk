//go:build tinygo

package main

import "encoding/json"

// guestSkillFailure — единая wire-модель ошибки first-party WASM-навыка.
// cause нужна только внутренним классификаторам и никогда не сериализуется.
type guestSkillFailure struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	Fixable *bool          `json:"fixable,omitempty"`
	cause   error
}

func (e *guestSkillFailure) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != "" {
		return e.Code
	}
	return e.Message
}

func (e *guestSkillFailure) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func newSkillFailure(cause error, code, message string) *guestSkillFailure {
	return &guestSkillFailure{Code: code, Message: message, cause: cause}
}

func newSkillFailureWithDetails(cause error, code, message string, details map[string]any) *guestSkillFailure {
	return &guestSkillFailure{Code: code, Message: message, Details: details, cause: cause}
}

func emitSkillFailure(failure *guestSkillFailure) int64 {
	body, err := json.Marshal(struct {
		OK    bool               `json:"ok"`
		Error *guestSkillFailure `json:"error"`
	}{OK: false, Error: failure})
	if err != nil {
		body = []byte(`{"ok":false,"error":{"code":"internal","message":"Не удалось подготовить ошибку навыка."}}`)
	}
	return writeJSON(body)
}

func writeSkillError(cause error, code, message string) int64 {
	return emitSkillFailure(newSkillFailure(cause, code, message))
}
