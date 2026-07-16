package httpapi

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/inotmustdie/subscriptions-service/internal/config"
	"github.com/inotmustdie/subscriptions-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

//go:embed swagger/*
var swaggerFS embed.FS

type subscriptionRepository interface {
	Create(ctx context.Context, subscription domain.Subscription) (domain.Subscription, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.Subscription, error)
	List(ctx context.Context, filter domain.SubscriptionFilter) ([]domain.Subscription, error)
	Update(ctx context.Context, subscription domain.Subscription) (domain.Subscription, error)
	Delete(ctx context.Context, id uuid.UUID) error
	CalculateTotalCost(ctx context.Context, filter domain.TotalCostFilter) (int, error)
}

type Handler struct {
	log  *slog.Logger
	repo subscriptionRepository
	cfg  config.Config
}

type createSubscriptionRequest struct {
	ServiceName string  `json:"service_name"`
	Price       int     `json:"price"`
	UserID      string  `json:"user_id"`
	StartDate   string  `json:"start_date"`
	EndDate     *string `json:"end_date,omitempty"`
}

type updateSubscriptionRequest = createSubscriptionRequest

type subscriptionResponse struct {
	ID          string  `json:"id"`
	ServiceName string  `json:"service_name"`
	Price       int     `json:"price"`
	UserID      string  `json:"user_id"`
	StartDate   string  `json:"start_date"`
	EndDate     *string `json:"end_date,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type totalCostResponse struct {
	Total       int     `json:"total"`
	UserID      *string `json:"user_id,omitempty"`
	ServiceName string  `json:"service_name,omitempty"`
	From        string  `json:"from"`
	To          string  `json:"to"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func NewHandler(log *slog.Logger, repo subscriptionRepository, cfg config.Config) *Handler {
	return &Handler{log: log, repo: repo, cfg: cfg}
}

func (h *Handler) Routes() http.Handler {
	router := chi.NewRouter()
	router.Use(h.requestLogger)
	router.Use(h.recoverer)

	swaggerFiles, err := fs.Sub(swaggerFS, "swagger")
	if err != nil {
		panic(err)
	}

	router.Get("/health", h.health)
	router.Handle("/swagger/*", http.StripPrefix("/swagger/", http.FileServer(http.FS(swaggerFiles))))

	router.Route("/subscriptions", func(r chi.Router) {
		r.Post("/", h.createSubscription)
		r.Get("/", h.listSubscriptions)
		r.Get("/total", h.totalCost)
		r.Get("/{id}", h.getSubscription)
		r.Put("/{id}", h.updateSubscription)
		r.Delete("/{id}", h.deleteSubscription)
	})

	return router
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": h.cfg.AppName,
	})
}

func (h *Handler) createSubscription(w http.ResponseWriter, r *http.Request) {
	var req createSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	subscription, err := requestToSubscription(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	created, err := h.repo.Create(r.Context(), subscription)
	if err != nil {
		h.log.Error("failed to create subscription", slog.Any("error", err))
		writeError(w, http.StatusInternalServerError, "failed to create subscription")
		return
	}

	writeJSON(w, http.StatusCreated, toSubscriptionResponse(created))
}

func (h *Handler) getSubscription(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	subscription, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}

		h.log.Error("failed to fetch subscription", slog.Any("error", err), slog.String("subscription_id", id.String()))
		writeError(w, http.StatusInternalServerError, "failed to fetch subscription")
		return
	}

	writeJSON(w, http.StatusOK, toSubscriptionResponse(subscription))
}

func (h *Handler) listSubscriptions(w http.ResponseWriter, r *http.Request) {
	filter, err := subscriptionFilterFromRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	subscriptions, err := h.repo.List(r.Context(), filter)
	if err != nil {
		h.log.Error("failed to list subscriptions", slog.Any("error", err))
		writeError(w, http.StatusInternalServerError, "failed to list subscriptions")
		return
	}

	response := make([]subscriptionResponse, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		response = append(response, toSubscriptionResponse(subscription))
	}

	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) updateSubscription(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var req updateSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	subscription, err := requestToSubscription(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	subscription.ID = id

	updated, err := h.repo.Update(r.Context(), subscription)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}

		h.log.Error("failed to update subscription", slog.Any("error", err), slog.String("subscription_id", id.String()))
		writeError(w, http.StatusInternalServerError, "failed to update subscription")
		return
	}

	writeJSON(w, http.StatusOK, toSubscriptionResponse(updated))
}

func (h *Handler) deleteSubscription(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.repo.Delete(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}

		h.log.Error("failed to delete subscription", slog.Any("error", err), slog.String("subscription_id", id.String()))
		writeError(w, http.StatusInternalServerError, "failed to delete subscription")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) totalCost(w http.ResponseWriter, r *http.Request) {
	filter, userIDString, err := totalCostFilterFromRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	total, err := h.repo.CalculateTotalCost(r.Context(), filter)
	if err != nil {
		h.log.Error("failed to calculate total cost", slog.Any("error", err))
		writeError(w, http.StatusInternalServerError, "failed to calculate total cost")
		return
	}

	writeJSON(w, http.StatusOK, totalCostResponse{
		Total:       total,
		UserID:      userIDString,
		ServiceName: filter.ServiceName,
		From:        domain.FormatMonth(filter.From),
		To:          domain.FormatMonth(filter.To),
	})
}

func requestToSubscription(req createSubscriptionRequest) (domain.Subscription, error) {
	userID, err := uuid.Parse(strings.TrimSpace(req.UserID))
	if err != nil {
		return domain.Subscription{}, errors.New("user_id must be a valid UUID")
	}

	startDate, err := domain.ParseMonth(req.StartDate)
	if err != nil {
		return domain.Subscription{}, err
	}

	var endDate *time.Time
	if req.EndDate != nil && strings.TrimSpace(*req.EndDate) != "" {
		parsedEndDate, err := domain.ParseMonth(*req.EndDate)
		if err != nil {
			return domain.Subscription{}, err
		}
		endDate = &parsedEndDate
	}

	if err := domain.ValidateSubscriptionFields(req.ServiceName, req.Price, userID, startDate, endDate); err != nil {
		return domain.Subscription{}, err
	}

	return domain.Subscription{
		ServiceName: strings.TrimSpace(req.ServiceName),
		Price:       req.Price,
		UserID:      userID,
		StartDate:   startDate,
		EndDate:     domain.NormalizeOptionalMonth(endDate),
	}, nil
}

func toSubscriptionResponse(subscription domain.Subscription) subscriptionResponse {
	var endDate *string
	if subscription.EndDate != nil {
		formatted := domain.FormatMonth(*subscription.EndDate)
		endDate = &formatted
	}

	return subscriptionResponse{
		ID:          subscription.ID.String(),
		ServiceName: subscription.ServiceName,
		Price:       subscription.Price,
		UserID:      subscription.UserID.String(),
		StartDate:   domain.FormatMonth(subscription.StartDate),
		EndDate:     endDate,
		CreatedAt:   subscription.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   subscription.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func subscriptionFilterFromRequest(r *http.Request) (domain.SubscriptionFilter, error) {
	filter := domain.SubscriptionFilter{
		Limit:  50,
		Offset: 0,
	}

	if rawUserID := strings.TrimSpace(r.URL.Query().Get("user_id")); rawUserID != "" {
		userID, err := uuid.Parse(rawUserID)
		if err != nil {
			return domain.SubscriptionFilter{}, errors.New("user_id must be a valid UUID")
		}
		filter.UserID = &userID
	}

	if serviceName := strings.TrimSpace(r.URL.Query().Get("service_name")); serviceName != "" {
		filter.ServiceName = serviceName
	}

	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil || limit <= 0 {
			return domain.SubscriptionFilter{}, errors.New("limit must be a positive integer")
		}
		filter.Limit = limit
	}

	if rawOffset := strings.TrimSpace(r.URL.Query().Get("offset")); rawOffset != "" {
		offset, err := strconv.Atoi(rawOffset)
		if err != nil || offset < 0 {
			return domain.SubscriptionFilter{}, errors.New("offset must be a non-negative integer")
		}
		filter.Offset = offset
	}

	return filter, nil
}

func totalCostFilterFromRequest(r *http.Request) (domain.TotalCostFilter, *string, error) {
	rawFrom := strings.TrimSpace(r.URL.Query().Get("from"))
	rawTo := strings.TrimSpace(r.URL.Query().Get("to"))
	if rawFrom == "" || rawTo == "" {
		return domain.TotalCostFilter{}, nil, errors.New("from and to query params are required in MM-YYYY format")
	}

	from, err := domain.ParseMonth(rawFrom)
	if err != nil {
		return domain.TotalCostFilter{}, nil, err
	}

	to, err := domain.ParseMonth(rawTo)
	if err != nil {
		return domain.TotalCostFilter{}, nil, err
	}

	if to.Before(from) {
		return domain.TotalCostFilter{}, nil, errors.New("to date cannot be earlier than from date")
	}

	filter := domain.TotalCostFilter{
		From: from,
		To:   to,
	}

	var userIDString *string
	if rawUserID := strings.TrimSpace(r.URL.Query().Get("user_id")); rawUserID != "" {
		userID, err := uuid.Parse(rawUserID)
		if err != nil {
			return domain.TotalCostFilter{}, nil, errors.New("user_id must be a valid UUID")
		}
		filter.UserID = &userID
		value := userID.String()
		userIDString = &value
	}

	if serviceName := strings.TrimSpace(r.URL.Query().Get("service_name")); serviceName != "" {
		filter.ServiceName = serviceName
	}

	return filter, userIDString, nil
}

func parseIDParam(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, errors.New("id must be a valid UUID")
	}

	return id, nil
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, errorResponse{Error: message})
}
