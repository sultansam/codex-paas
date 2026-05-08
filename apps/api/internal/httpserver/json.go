package httpserver

import (
	"encoding/json"
	"net/http"
)

func jsonDecoder(r *http.Request) *json.Decoder {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder
}
