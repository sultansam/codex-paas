package httpserver

import "net/http"

func writeData(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, envelope{"data": data})
}

func writeError(w http.ResponseWriter, status int, code, message string, details any) {
	payload := envelope{
		"error": envelope{
			"code":    code,
			"message": message,
		},
	}
	if details != nil {
		payload["error"].(envelope)["details"] = details
	}
	writeJSON(w, status, payload)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	decoder := jsonDecoder(r)
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON", nil)
		return false
	}
	return true
}
