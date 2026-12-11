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

# EDK2 timestamp: latest of edk2, edk2-platforms, and edk2-non-osi submodule commits
EDK2_TIMESTAMP := $(shell git -C third_party/edk2 log -1 --format=%ct 2>/dev/null || echo 0)
EDK2_PLATFORMS_TIMESTAMP := $(shell git -C third_party/edk2-platforms log -1 --format=%ct 2>/dev/null || echo 0)
EDK2_NONOSI_TIMESTAMP := $(shell git -C third_party/edk2-non-osi log -1 --format=%ct 2>/dev/null || echo 0)
EDK2_SOURCE_DATE_EPOCH := $(shell \
	max=$(EDK2_TIMESTAMP); \
	if [ $(EDK2_PLATFORMS_TIMESTAMP) -gt $$max ]; then max=$(EDK2_PLATFORMS_TIMESTAMP); fi; \
	if [ $(EDK2_NONOSI_TIMESTAMP) -gt $$max ]; then max=$(EDK2_NONOSI_TIMESTAMP); fi; \
	echo $$max)

# Allow overriding via command line or environment
BUILD_TIMESTAMP ?= $(IPXE_BUILD_TIMESTAMP)
SOURCE_DATE_EPOCH ?= $(EDK2_SOURCE_DATE_EPOCH)

# Print calculated timestamps (useful for CI to capture for commit messages)
.PHONY: print-timestamps
print-timestamps:
	@echo "BUILD_TIMESTAMP=$(BUILD_TIMESTAMP)"
	@echo "SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH)"

# Local customizations to the above.
ifneq ($(wildcard Makefile.defaults),)
include Makefile.defaults
endif

all:
	$(error Please request a specific thing, there is no default target)

# Clean build artifacts
.PHONY: clean
clean:
	@echo "Cleaning EDK2 BaseTools..."
	-$(MAKE) -C third_party/edk2/BaseTools clean 2>/dev/null || true
	@echo "Cleaning iPXE build artifacts..."
	-$(MAKE) -C third_party/ipxe/src clean 2>/dev/null || true
	@echo "Cleaning EDK2 Build directory..."
	rm -rf third_party/Build
	@echo "Clean complete."

.PHONY: clean-ipxe
clean-ipxe:
	-$(MAKE) -C third_party/ipxe/src clean 2>/dev/null || true

.PHONY: clean-edk2
clean-edk2:
	-$(MAKE) -C third_party/edk2/BaseTools clean 2>/dev/null || true
	rm -rf third_party/Build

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
	$(MAKE) -C third_party/ipxe/src \
	CROSS=aarch64-linux-gnu- \
	$(IPXE_BUILD_ARGS) \
	bin-arm64-efi/snp.efi
	mkdir -p ipxe/bin
	cp third_party/ipxe/src/bin/ipxe.pxe ipxe/bin/
	cp third_party/ipxe/src/bin/undionly.kpxe ipxe/bin/
	cp third_party/ipxe/src/bin-x86_64-efi/ipxe.efi ipxe/bin/ipxe-x64.efi
	cp third_party/ipxe/src/bin-i386-efi/ipxe.efi ipxe/bin/ipxe-i386.efi
	cp third_party/ipxe/src/bin-arm64-efi/snp.efi ipxe/bin/snp-arm64.efi


# Raspberry Pi 4 vendor firmware
#
# These files come unchanged from the raspberrypi/firmware repository. We
# download each file at a pinned commit instead of using a git submodule,
# because that repository is larger than 1 GB. rpi4/firmware.sha256 holds
# the expected checksums, and the download fails if a file does not match.
#
# To update, set RPI_FIRMWARE_COMMIT to a new commit on the stable branch and
# run 'make update-rpi4-firmware-checksums', then review and commit the result.
RPI_FIRMWARE_COMMIT := ba22330437d0aaae38ee01dc333e3210536a8333
RPI_FIRMWARE_URL := https://raw.githubusercontent.com/raspberrypi/firmware/$(RPI_FIRMWARE_COMMIT)/boot
RPI4_FIRMWARE_FILES := \
	bootcode.bin \
	start4.elf \
	fixup4.dat \
	bcm2711-rpi-4-b.dtb \
	bcm2711-rpi-400.dtb \
	bcm2711-rpi-cm4.dtb

.PHONY: download-rpi4-firmware
download-rpi4-firmware:
	mkdir -p rpi4/bin
	for f in $(RPI4_FIRMWARE_FILES); do \
		curl -fsSL --retry 3 -o rpi4/bin/$$f $(RPI_FIRMWARE_URL)/$$f || exit 1; \
	done

.PHONY: update-rpi4-firmware
update-rpi4-firmware: download-rpi4-firmware
	cd rpi4/bin && sha256sum -c ../firmware.sha256

.PHONY: update-rpi4-firmware-checksums
update-rpi4-firmware-checksums: download-rpi4-firmware
	cd rpi4/bin && sha256sum $(RPI4_FIRMWARE_FILES) > ../firmware.sha256

# Raspberry Pi 4 UEFI firmware build target
#
# Builds RPI_EFI.fd from TianoCore EDK2 sources. This is the UEFI firmware
# that runs on the Pi after the GPU firmware loads it.
#
# Local patches from patches/ are applied to edk2-platforms before the build.
# A patch that is already applied is skipped. A patch that does not apply
# stops the build, so that an unpatched firmware is never produced.
.PHONY: update-rpi4
update-rpi4:
	@echo "Applying local patches to EDK2..."
	@for patch in $(HERE)/patches/*.patch; do \
		if git -C $(HERE)/third_party/edk2-platforms apply --reverse --check "$$patch" 2>/dev/null; then \
			echo "Already applied: $$patch"; \
		else \
			echo "Applying $$patch..."; \
			git -C $(HERE)/third_party/edk2-platforms apply "$$patch" || exit 1; \
		fi; \
	done
	@echo "Building EDK2 BaseTools..."
	cd third_party/edk2 && \
	. ./edksetup.sh && \
	$(MAKE) -C BaseTools
	@echo "Building RPi4 UEFI firmware (RPI_EFI.fd)..."
	export GCC_AARCH64_PREFIX=aarch64-linux-gnu- && \
	export WORKSPACE=$(HERE)/third_party && \
	export PACKAGES_PATH=$(HERE)/third_party/edk2:$(HERE)/third_party/edk2-platforms:$(HERE)/third_party/edk2-non-osi && \
	export SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH) && \
	cd third_party && \
	. edk2/edksetup.sh && \
	build -a AARCH64 -t GCC -p edk2-platforms/Platform/RaspberryPi/RPi4/RPi4.dsc -b RELEASE
	@echo "Copying UEFI firmware to rpi4/bin/..."
	mkdir -p rpi4/bin
	cp third_party/Build/RPi4/RELEASE_GCC/FV/RPI_EFI.fd rpi4/bin/
	@echo "Restoring patched vendor sources..."
	git -C $(HERE)/third_party/edk2-platforms restore .
	@echo "UEFI firmware build complete."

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

.PHONY: docker-update-rpi4
docker-update-rpi4: docker-image
	@echo "Using SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH)"
	$(DOCKER_RUN) make clean-edk2 update-rpi4 SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH)

# Builds all binaries in one container, so that no code from the
# workspace runs on the host after the third-party build code has run.
.PHONY: docker-update-binaries
docker-update-binaries: docker-image
	@echo "Using BUILD_TIMESTAMP=$(BUILD_TIMESTAMP) SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH)"
	$(DOCKER_RUN) make clean-ipxe update-ipxe clean-edk2 update-rpi4 \
		BUILD_TIMESTAMP=$(BUILD_TIMESTAMP) SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH) IPXE_GITVERSION=$(IPXE_GITVERSION)

.PHONY: docker-clean
docker-clean: docker-image
	$(DOCKER_RUN) make clean
