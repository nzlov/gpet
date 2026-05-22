APP_NAME ?= gpet
BIN_DIR ?= bin
TARGET ?= ./cmd/gpet-gtk4
CGO_ENABLED ?= 1
DEV ?= false
EXTRA_TAGS ?=

ifeq ($(DEV),true)
BUILD_FLAGS := $(if $(EXTRA_TAGS),-tags $(EXTRA_TAGS) ,)-buildvcs=false -gcflags=all="-l"
else
ifneq ($(strip $(EXTRA_TAGS)),)
BUILD_FLAGS := -tags production,$(EXTRA_TAGS) -trimpath -buildvcs=false -ldflags="-w -s"
else
BUILD_FLAGS := -tags production -trimpath -buildvcs=false -ldflags="-w -s"
endif
endif

.PHONY: all build linux-build clean

all: build

build: linux-build

linux-build:
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=$(CGO_ENABLED) go build $(BUILD_FLAGS) -o $(BIN_DIR)/$(APP_NAME) $(TARGET)

clean:
	rm -f $(BIN_DIR)/$(APP_NAME)
