.PHONY: build install uninstall

BINARY   := server-health-monitor
BIN_DIR  ?= /usr/local/bin
UNIT_DIR ?= /etc/systemd/system

build: $(BINARY)

$(BINARY): main.go go.mod
	go build -o $(BINARY) .

install: build
	install -m 755 $(BINARY) $(BIN_DIR)/$(BINARY)
	install -m 644 $(BINARY).service $(UNIT_DIR)/$(BINARY).service
	systemctl daemon-reload
	systemctl enable --now $(BINARY)

uninstall:
	-systemctl stop $(BINARY)
	-systemctl disable $(BINARY)
	rm -f $(BIN_DIR)/$(BINARY)
	rm -f $(UNIT_DIR)/$(BINARY).service
	systemctl daemon-reload
