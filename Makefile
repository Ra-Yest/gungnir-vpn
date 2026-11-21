PYTHON ?= python

.PHONY: gen check-gen test-go test-flutter check-wcag check-secrets check-elf16k check-all

gen:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) build/scripts/gen.py

check-gen:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) build/scripts/check_gen.py

test-go:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) build/scripts/gate_go.py

test-flutter:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) build/scripts/gate_flutter.py

check-wcag:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) build/scripts/check_wcag.py

check-secrets:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) build/scripts/check_secrets.py

check-elf16k:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) build/scripts/check_elf16k.py

check-all: check-gen check-secrets check-wcag test-go test-flutter
