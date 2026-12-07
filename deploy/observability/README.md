# Observability (plan Task 2.6)

- `otel-collector.yaml`: the collector on each app VM (`deploy/compose/app.yml`); deploy.sh copies it next to the compose file.
- `alerts.yaml` + `alerts_test.yaml`: paging alerts for Grafana Cloud's ruler (`mimirtool rules load alerts.yaml`), unit-tested with promtool (command in the test file).
- `dashboard.json`: import into Grafana Cloud (Dashboards > New > Import), pick the stack's Prometheus data source.

Metric names are the OTLP ones as Grafana Cloud stores them: see `backend/TOOLS.md`.
