// Package httpapi exposes the use cases over HTTP using Echo.
package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/neslip/go-shipment-state-machine/internal/app"
	"github.com/neslip/go-shipment-state-machine/internal/domain"
)

type Handler struct {
	svc *app.Service
}

func Register(e *echo.Echo, svc *app.Service) {
	h := &Handler{svc: svc}

	e.GET("/healthz", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })
	e.POST("/shipments", h.create)
	e.GET("/shipments/:id", h.get)
	e.POST("/shipments/:id/transitions", h.transition)
	e.GET("/shipments/:id/events", h.events)
}

type createShipmentRequest struct {
	OrderID        string `json:"order_id"`
	DeliveryMethod string `json:"delivery_method"`
}

type transitionRequest struct {
	To              string `json:"to"`
	Reason          string `json:"reason"`
	Actor           string `json:"actor"`
	ExpectedVersion *int   `json:"expected_version,omitempty"`
}

type shipmentResponse struct {
	ID                 string    `json:"id"`
	OrderID            string    `json:"order_id"`
	DeliveryMethod     string    `json:"delivery_method"`
	Status             string    `json:"status"`
	Attempts           int       `json:"attempts"`
	Version            int       `json:"version"`
	AllowedTransitions []string  `json:"allowed_transitions"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type eventResponse struct {
	Sequence   int       `json:"sequence"`
	From       string    `json:"from,omitempty"`
	To         string    `json:"to"`
	Reason     string    `json:"reason,omitempty"`
	Actor      string    `json:"actor"`
	OccurredAt time.Time `json:"occurred_at"`
}

type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (h *Handler) create(c echo.Context) error {
	var req createShipmentRequest
	if err := c.Bind(&req); err != nil {
		return badRequest(c)
	}
	sh, err := h.svc.Create(c.Request().Context(), app.CreateInput{
		OrderID: req.OrderID,
		Method:  domain.DeliveryMethod(req.DeliveryMethod),
	})
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusCreated, toShipmentResponse(sh))
}

func (h *Handler) get(c echo.Context) error {
	sh, err := h.svc.Get(c.Request().Context(), c.Param("id"))
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toShipmentResponse(sh))
}

func (h *Handler) transition(c echo.Context) error {
	var req transitionRequest
	if err := c.Bind(&req); err != nil {
		return badRequest(c)
	}
	sh, err := h.svc.Transition(c.Request().Context(), c.Param("id"), app.TransitionInput{
		To:              domain.Status(req.To),
		Reason:          req.Reason,
		Actor:           req.Actor,
		ExpectedVersion: req.ExpectedVersion,
	})
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toShipmentResponse(sh))
}

func (h *Handler) events(c echo.Context) error {
	evs, err := h.svc.Events(c.Request().Context(), c.Param("id"))
	if err != nil {
		return writeError(c, err)
	}
	out := make([]eventResponse, 0, len(evs))
	for _, e := range evs {
		out = append(out, eventResponse{
			Sequence:   e.Sequence,
			From:       string(e.From),
			To:         string(e.To),
			Reason:     e.Reason,
			Actor:      e.Actor,
			OccurredAt: e.OccurredAt,
		})
	}
	return c.JSON(http.StatusOK, out)
}

func toShipmentResponse(s domain.Shipment) shipmentResponse {
	allowed := domain.AllowedTransitions(s)
	names := make([]string, 0, len(allowed))
	for _, st := range allowed {
		names = append(names, string(st))
	}
	return shipmentResponse{
		ID:                 s.ID,
		OrderID:            s.OrderID,
		DeliveryMethod:     string(s.Method),
		Status:             string(s.Status),
		Attempts:           s.Attempts,
		Version:            s.Version,
		AllowedTransitions: names,
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
	}
}

func badRequest(c echo.Context) error {
	return c.JSON(http.StatusBadRequest, errorResponse{Error: errorBody{Code: "bad_request", Message: "malformed JSON body"}})
}

func writeError(c echo.Context, err error) error {
	status, code := classify(err)
	msg := err.Error()
	if status == http.StatusInternalServerError {
		c.Logger().Error(err)
		msg = "internal error"
	}
	return c.JSON(status, errorResponse{Error: errorBody{Code: code, Message: msg}})
}

func classify(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "not_found"
	case errors.Is(err, domain.ErrInvalidInput):
		return http.StatusUnprocessableEntity, "invalid_input"
	case errors.Is(err, domain.ErrReasonRequired):
		return http.StatusUnprocessableEntity, "reason_required"
	case errors.Is(err, domain.ErrMaxAttemptsReached):
		return http.StatusConflict, "max_attempts_reached"
	case errors.Is(err, domain.ErrInvalidTransition):
		return http.StatusConflict, "invalid_transition"
	case errors.Is(err, domain.ErrVersionConflict):
		return http.StatusConflict, "version_conflict"
	default:
		return http.StatusInternalServerError, "internal"
	}
}
