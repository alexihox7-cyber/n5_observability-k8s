IMAGE := crud-example:0.1.0
CLUSTER := observability
NS := default
MON_NS := monitoring

.PHONY: cluster build load install-monitoring install-app upgrade uninstall clean port-forward load-test

# Поднять локальный kind-кластер
cluster:
	kind create cluster --config kind-config.yaml

# Собрать докер-образ приложения
build:
	docker build -t $(IMAGE) ./app

# Загрузить образ в kind (иначе нода не найдёт IfNotPresent)
load:
	kind load docker-image $(IMAGE) --name $(CLUSTER)

# Поставить kube-prometheus-stack
install-monitoring:
	helm repo add prometheus-community https://prometheus-community.github.io/helm-charts || true
	helm repo update
	helm upgrade --install monitoring prometheus-community/kube-prometheus-stack \
		-n $(MON_NS) --create-namespace \
		-f helm/monitoring-values.yaml \
		--wait --timeout 10m

# Поставить наше приложение
install-app:
	helm upgrade --install crud-example ./helm/crud-example -n $(NS)

# Полный апгрейд
upgrade: build load install-app

# Снести всё
uninstall:
	-helm uninstall crud-example -n $(NS)
	-helm uninstall monitoring -n $(MON_NS)
	-kubectl delete ns $(MON_NS)

clean: uninstall
	-kind delete cluster --name $(CLUSTER)

# Открыть UI: Prometheus, Grafana, Alertmanager
port-forward:
	@echo "Prometheus: http://localhost:9090"
	@echo "Grafana:    http://localhost:3000  (admin / admin123)"
	@echo "Alertmanager: http://localhost:9093"
	kubectl -n $(MON_NS) port-forward svc/monitoring-kube-prometheus-prometheus 9090:9090 &
	kubectl -n $(MON_NS) port-forward svc/monitoring-grafana 3000:80 &
	kubectl -n $(MON_NS) port-forward svc/monitoring-kube-prometheus-alertmanager 9093:9093

# Нагенерить трафика, в т.ч. 5xx — чтобы алерт сработал
load-test:
	@echo "Открываю port-forward на приложение..."
	kubectl port-forward svc/crud-example 8080:80 &
	sleep 2
	@echo "Шлю запросы..."
	for i in $$(seq 1 50); do \
		curl -s http://localhost:8080/items > /dev/null; \
		curl -s -X POST http://localhost:8080/items -H 'Content-Type: application/json' -d '{"name":"x","price":1}' > /dev/null; \
		curl -s http://localhost:8080/items/9999 > /dev/null; \
		curl -s -X POST http://localhost:8080/items -H 'Content-Type: application/json' -d 'broken-json' > /dev/null; \
	done
	@echo "Готово. Можно смотреть Grafana."
