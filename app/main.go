package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Item — простая сущность для CRUD.
type Item struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Price int    `json:"price"`
}

// Память — самый простой стораж, нам тут БД не нужна.
var (
	store  = map[int]Item{}
	nextID = 1
	mu     sync.Mutex
)

// Метрики Prometheus.
// httpRequestsTotal — счётчик запросов по методу, пути и статусу.
// httpRequestDuration — гистограмма латентности запросов.
var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path", "status"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)
)

// statusRecorder нужен, чтобы достать статус-код из ResponseWriter
// (стандартный http.ResponseWriter его не отдаёт).
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// metricsMiddleware — оборачивает любой handler и считает метрики.
func metricsMiddleware(path string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		h(rec, r)
		duration := time.Since(start).Seconds()

		httpRequestsTotal.WithLabelValues(r.Method, path, strconv.Itoa(rec.status)).Inc()
		httpRequestDuration.WithLabelValues(r.Method, path).Observe(duration)
	}
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// itemsHandler разруливает GET (список) и POST (создать).
func itemsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	switch r.Method {
	case http.MethodGet:
		mu.Lock()
		list := make([]Item, 0, len(store))
		for _, v := range store {
			list = append(list, v)
		}
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(list)

	case http.MethodPost:
		var in Item
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
			return
		}
		mu.Lock()
		in.ID = nextID
		nextID++
		store[in.ID] = in
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(in)

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// itemByIDHandler разруливает GET/PUT/DELETE по /items/{id}.
func itemByIDHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	idStr := strings.TrimPrefix(r.URL.Path, "/items/")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, `{"error":"bad id"}`, http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		mu.Lock()
		v, ok := store[id]
		mu.Unlock()
		if !ok {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(v)

	case http.MethodPut:
		var in Item
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
			return
		}
		mu.Lock()
		_, ok := store[id]
		if !ok {
			mu.Unlock()
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		in.ID = id
		store[id] = in
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(in)

	case http.MethodDelete:
		mu.Lock()
		_, ok := store[id]
		if !ok {
			mu.Unlock()
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		delete(store, id)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func main() {
	mux := http.NewServeMux()

	// Эндпоинты приложения.
	mux.HandleFunc("/health", metricsMiddleware("/health", healthHandler))
	mux.HandleFunc("/items", metricsMiddleware("/items", itemsHandler))
	mux.HandleFunc("/items/", metricsMiddleware("/items/:id", itemByIDHandler))

	// Метрики для Prometheus.
	mux.Handle("/metrics", promhttp.Handler())

	addr := ":8080"
	log.Printf("crud-example listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
