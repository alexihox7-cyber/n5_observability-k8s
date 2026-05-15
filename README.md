# crud-example: Observability в Kubernetes (Helm)

Домашка по теме **Observability в Kubernetes**, вариант 2 — через Helm
и `kube-prometheus-stack` (10 баллов).

В проекте:

- небольшое CRUD-приложение на Go с эндпоинтом `/metrics`
- Helm-чарт приложения с `ServiceMonitor` и `PrometheusRule` (2 алерта)
- `helm/monitoring-values.yaml` для `kube-prometheus-stack`
- Grafana-дашборд с 3 панелями, провижится автоматически через ConfigMap
- всё крутится локально в `kind`

---

## Структура репозитория

```
.
├── app/                                    # исходники приложения
│   ├── main.go                             # CRUD + /metrics (prometheus client)
│   ├── go.mod
│   └── Dockerfile
├── helm/
│   ├── crud-example/                       # Helm-чарт приложения
│   │   ├── Chart.yaml
│   │   ├── values.yaml
│   │   ├── dashboards/
│   │   │   └── crud-example.json           # экспорт дашборда (для удобства)
│   │   └── templates/
│   │       ├── _helpers.tpl
│   │       ├── deployment.yaml
│   │       ├── service.yaml
│   │       ├── servicemonitor.yaml         # ← обязательный пункт задания
│   │       └── prometheusrule.yaml         # ← обязательный пункт задания
│   └── monitoring-values.yaml              # values для kube-prometheus-stack
├── kind-config.yaml
├── Makefile
├── screenshots/                            # сюда положены скрины
│   ├── 01-helm-list.png
│   ├── 02-prometheus-targets.png
│   ├── 03-prometheus-alerts.png
│   └── 04-grafana-dashboard.png
└── README.md
```

---

## Что считаем за метрики

Приложение отдаёт стандартный набор HTTP-метрик в формате Prometheus:

| Метрика                            | Тип       | Что считаем |
|------------------------------------|-----------|-------------|
| `http_requests_total`              | Counter   | запросы по `method`, `path`, `status` |
| `http_request_duration_seconds`    | Histogram | латентность ответов по `method`, `path` |
| плюс встроенные `go_*`, `process_*`| —         | даёт сама библиотека `client_golang` |

Этого достаточно для RPS, error rate и латентности (p50/p95).

---

## Быстрый старт

> Нужно: Docker, kind, kubectl, helm.

```bash
# 1) поднимаем kind-кластер
make cluster

# 2) собираем образ приложения и закидываем в kind
make build
make load

# 3) ставим стек мониторинга (kube-prometheus-stack)
make install-monitoring

# 4) ставим приложение
make install-app

# 5) port-forward UI'ям
make port-forward
# Prometheus:   http://localhost:9090
# Grafana:      http://localhost:3000  (admin / admin123)
# Alertmanager: http://localhost:9093
```

Коротко:

```bash
kind create cluster --config kind-config.yaml
docker build -t crud-example:0.1.0 ./app
kind load docker-image crud-example:0.1.0 --name observability

helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
helm install monitoring prometheus-community/kube-prometheus-stack \
  -n monitoring --create-namespace \
  -f helm/monitoring-values.yaml --wait

helm install crud-example ./helm/crud-example
