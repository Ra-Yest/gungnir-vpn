PYTHON ?= python

.PHONY: gen gen-proto gen-reasons check check-gen check-secrets check-versions check-wcag test test-scripts test-go test-flutter

gen: gen-proto gen-reasons

gen-proto:
	$(PYTHON) api/tools/gen_proto.py

gen-reasons:
	$(PYTHON) api/tools/gen_reasons.py

check-gen:
	$(PYTHON) build/scripts/check_gen.py

check-secrets:
	$(PYTHON) build/scripts/check_secrets.py

check-versions:
	$(PYTHON) build/scripts/check_versions.py

check-wcag:
	$(PYTHON) build/scripts/check_wcag.py

test-scripts:
	$(PYTHON) -m unittest discover -s build/scripts/tests -v
	$(PYTHON) -m unittest build/installer/test_installer.py api/tools/test_gen_reasons.py -v

test-go:
	$(PYTHON) build/scripts/gate_go.py

test-flutter:
	$(PYTHON) build/scripts/gate_flutter.py

check: check-gen check-secrets check-versions check-wcag test-scripts test-go test-flutter

test: test-scripts test-go test-flutter
