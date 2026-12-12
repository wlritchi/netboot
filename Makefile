# netboot/Makefile

THIS := $(abspath $(lastword $(MAKEFILE_LIST)))
HERE := $(patsubst %/,%,$(dir $(THIS)))

GOCMD:=go

# Reproducible build timestamps
#
# These are calculated from git commit timestamps to ensure reproducible builds.
# Override with explicit values if needed (e.g., BUILD_TIMESTAMP=1234567890).

# iPXE timestamp: later of iPXE submodule commit or boot.ipxe modification
IPXE_SUBMODULE_TIMESTAMP := $(shell git -C third_party/ipxe log -1 --format=%ct 2>/dev/null || echo 0)
BOOT_IPXE_TIMESTAMP := $(shell git log -1 --format=%ct -- pixiecore/boot.ipxe 2>/dev/null || echo 0)
IPXE_BUILD_TIMESTAMP := $(shell \
	if [ $(IPXE_SUBMODULE_TIMESTAMP) -gt $(BOOT_IPXE_TIMESTAMP) ]; then \
		echo $(IPXE_SUBMODULE_TIMESTAMP); \
	else \
		echo $(BOOT_IPXE_TIMESTAMP); \
	fi)

# Allow overriding via command line or environment
BUILD_TIMESTAMP ?= $(IPXE_BUILD_TIMESTAMP)

# Print calculated timestamps (useful for CI to capture for commit messages)
.PHONY: print-timestamps
print-timestamps:
	@echo "BUILD_TIMESTAMP=$(BUILD_TIMESTAMP)"

# Local customizations to the above.
ifneq ($(wildcard Makefile.defaults),)
include Makefile.defaults
endif

all:
	$(error Please request a specific thing, there is no default target)

# Clean build artifacts
.PHONY: clean
clean: clean-ipxe

.PHONY: clean-ipxe
clean-ipxe:
	-$(MAKE) -C third_party/ipxe/src clean 2>/dev/null || true

.PHONY: build
build:
	$(GOCMD) install -v ./cmd/pixiecore

.PHONY: test
test:
	$(GOCMD) test ./...
	$(GOCMD) test -race ./...

.PHONY: lint
lint:
	$(GOCMD) vet ./...

# iPXE puts its git commit in its version string. Give the commit
# explicitly, because git in the build container cannot always find the
# submodule's git directory (for example, in a git worktree).
IPXE_GITVERSION ?= $(shell git -C third_party/ipxe rev-parse HEAD 2>/dev/null)

IPXE_BUILD_ARGS = EMBED=$(HERE)/pixiecore/boot.ipxe BUILD_TIMESTAMP=$(BUILD_TIMESTAMP) GITVERSION=$(IPXE_GITVERSION)

.PHONY: update-ipxe
update-ipxe:
	$(MAKE) -C third_party/ipxe/src \
	$(IPXE_BUILD_ARGS) \
	bin/ipxe.pxe \
	bin/undionly.kpxe \
	bin-x86_64-efi/ipxe.efi \
	bin-i386-efi/ipxe.efi
	mkdir -p ipxe/bin
	cp third_party/ipxe/src/bin/ipxe.pxe ipxe/bin/
	cp third_party/ipxe/src/bin/undionly.kpxe ipxe/bin/
	cp third_party/ipxe/src/bin-x86_64-efi/ipxe.efi ipxe/bin/ipxe-x64.efi
	cp third_party/ipxe/src/bin-i386-efi/ipxe.efi ipxe/bin/ipxe-i386.efi

# Docker-based build targets
#
# These targets run the builds in the toolchain image from
# dockerfiles/build, which pins the compiler and the Debian packages. The
# output files belong to the calling user. Rootless Docker maps the root
# user of the container to the calling user, so the container runs as
# root there. Other Docker installations run the container as the calling
# user. The builds have no network access, because they must use only
# the sources in this repository. Each build cleans first, because old
# build artifacts can contain paths from the host.

BUILD_IMAGE := netboot-build
DOCKER_USER = $(if $(findstring rootless,$(shell docker info -f '{{.SecurityOptions}}' 2>/dev/null)),,--user $(shell id -u):$(shell id -g))
DOCKER_RUN = docker run --rm --network none $(DOCKER_USER) -e HOME=/tmp \
	-v $(HERE):/netboot -w /netboot $(BUILD_IMAGE)

.PHONY: docker-image
docker-image:
	docker build -t $(BUILD_IMAGE) $(HERE)/dockerfiles/build

.PHONY: docker-update-ipxe
docker-update-ipxe: docker-image
	@echo "Using BUILD_TIMESTAMP=$(BUILD_TIMESTAMP)"
	$(DOCKER_RUN) make clean-ipxe update-ipxe BUILD_TIMESTAMP=$(BUILD_TIMESTAMP) IPXE_GITVERSION=$(IPXE_GITVERSION)

# Builds all binaries in one container, so that no code from the
# workspace runs on the host after the third-party build code has run.
.PHONY: docker-update-binaries
docker-update-binaries: docker-image
	@echo "Using BUILD_TIMESTAMP=$(BUILD_TIMESTAMP)"
	$(DOCKER_RUN) make clean-ipxe update-ipxe \
		BUILD_TIMESTAMP=$(BUILD_TIMESTAMP) IPXE_GITVERSION=$(IPXE_GITVERSION)

.PHONY: docker-clean
docker-clean: docker-image
	$(DOCKER_RUN) make clean
