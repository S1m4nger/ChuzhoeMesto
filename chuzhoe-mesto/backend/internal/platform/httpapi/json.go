package httpapi

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
)

func Respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func Fail(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	Respond(w, status, map[string]any{"error": map[string]any{"code": code, "message": message, "request_id": r.Context().Value(requestKey{})}})
}

func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		Fail(w, r, 415, "json_required", "Требуется JSON")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(&struct{}{}) != io.EOF {
		Fail(w, r, 400, "invalid_input", "Проверьте формат и размер данных")
		return false
	}
	return true
}

func InternalError(w http.ResponseWriter, r *http.Request) {
	Fail(w, r, 500, "internal_error", "Не удалось выполнить запрос")
}
