package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/neslip/go-shipment-state-machine/internal/adapters/httpapi"
	"github.com/neslip/go-shipment-state-machine/internal/adapters/store"
	"github.com/neslip/go-shipment-state-machine/internal/app"
)

func newServer() *echo.Echo {
	e := echo.New()
	httpapi.Register(e, app.NewService(store.NewMemory()))
	return e
}

func do(t *testing.T, e *echo.Echo, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	var out map[string]any
	if strings.HasPrefix(strings.TrimSpace(rec.Body.String()), "{") {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	}
	return rec, out
}

func errorCode(body map[string]any) string {
	errObj, _ := body["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	return code
}

func TestCreateAndTransition(t *testing.T) {
	e := newServer()

	rec, body := do(t, e, http.MethodPost, "/shipments", `{"order_id":"ord_42","delivery_method":"home_delivery"}`)
	require.Equal(t, http.StatusCreated, rec.Code)
	id := body["id"].(string)
	assert.Equal(t, "created", body["status"])
	assert.ElementsMatch(t, []any{"in_transit", "cancelled"}, body["allowed_transitions"])

	rec, body = do(t, e, http.MethodPost, "/shipments/"+id+"/transitions", `{"to":"in_transit","actor":"dispatcher"}`)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "in_transit", body["status"])
	assert.EqualValues(t, 1, body["attempts"])

	req := httptest.NewRequest(http.MethodGet, "/shipments/"+id+"/events", nil)
	evRec := httptest.NewRecorder()
	e.ServeHTTP(evRec, req)
	require.Equal(t, http.StatusOK, evRec.Code)
	var events []map[string]any
	require.NoError(t, json.Unmarshal(evRec.Body.Bytes(), &events))
	require.Len(t, events, 2)
	assert.Equal(t, "dispatcher", events[1]["actor"])
}

func TestErrorMapping(t *testing.T) {
	e := newServer()
	_, body := do(t, e, http.MethodPost, "/shipments", `{"order_id":"ord_1","delivery_method":"store_pickup"}`)
	id := body["id"].(string)

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"malformed body", http.MethodPost, "/shipments", `{`, http.StatusBadRequest, "bad_request"},
		{"missing order", http.MethodPost, "/shipments", `{"delivery_method":"home_delivery"}`, http.StatusUnprocessableEntity, "invalid_input"},
		{"unknown method", http.MethodPost, "/shipments", `{"order_id":"o","delivery_method":"drone"}`, http.StatusUnprocessableEntity, "invalid_input"},
		{"not found", http.MethodGet, "/shipments/nope", ``, http.StatusNotFound, "not_found"},
		{"invalid transition", http.MethodPost, "/shipments/" + id + "/transitions", `{"to":"in_transit"}`, http.StatusConflict, "invalid_transition"},
		{"reason required", http.MethodPost, "/shipments/" + id + "/transitions", `{"to":"cancelled"}`, http.StatusUnprocessableEntity, "reason_required"},
		{"stale version", http.MethodPost, "/shipments/" + id + "/transitions", `{"to":"ready_for_pickup","expected_version":7}`, http.StatusConflict, "version_conflict"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, body := do(t, e, tt.method, tt.path, tt.body)
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantCode, errorCode(body))
		})
	}
}
