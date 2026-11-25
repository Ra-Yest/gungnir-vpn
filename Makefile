PYTHON ?= python

.PHONY: gen gen-proto gen-reasons check check-gen check-secrets check-wcag test test-scripts test-go test-flutter

gen: gen-proto gen-reasons

gen-proto:
	$(PYTHON) -c "import os; os.makedirs('api/gen/go/engine/v1', exist_ok=True); os.makedirs('api/gen/dart/lib/engine/v1', exist_ok=True)"
	protoc -I api --go_out=api/gen/go/engine/v1 --go_opt=paths=source_relative --dart_out=api/gen/dart/lib/engine/v1 api/engine.proto

gen-reasons:
	$(PYTHON) api/tools/gen_reasons.py

check-gen:
	$(PYTHON) build/scripts/check_gen.py

check-secrets:
	$(PYTHON) build/scripts/check_secrets.py

check-wcag:
	$(PYTHON) build/scripts/check_wcag.py

test-scripts:
	$(PYTHON) -m unittest discover -s build/scripts/tests -v

test-go:
	$(PYTHON) build/scripts/gate_go.py

test-flutter:
	$(PYTHON) build/scripts/gate_flutter.py

check: check-gen check-secrets check-wcag test-scripts test-go test-flutter

test: test-scripts test-go test-flutter
