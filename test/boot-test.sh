#!/usr/bin/env bash
#
# Boots QEMU guests from pixiecore and checks that each guest loads an
# iPXE binary over TFTP and then fetches its kernel and initrd over HTTP.
# The guests do not boot an OS. The initrd is a placeholder file. The
# kernel is a placeholder file for BIOS guests, which accept any file as a
# PXE image, and an iPXE EFI binary from ipxe/bin for UEFI guests, which
# accept only EFI images.
#
# Usage: test/boot-test.sh PIXIECORE [GUEST...]
#
# GUEST is x86-bios, x86-uefi or arm64-uefi. The default is all guests.
#
# The script changes network interfaces. Run it in a new network
# namespace, as root or in a new user namespace:
#
#   sudo unshare -n test/boot-test.sh ./pixiecore
#   unshare -rn test/boot-test.sh ./pixiecore
#
# It needs ip, dnsmasq, qemu-system-x86_64, the iPXE ROM for virtio-net
# and OVMF. The arm64-uefi guest also needs qemu-system-aarch64 and AAVMF.
# Set OVMF_CODE, OVMF_VARS, AAVMF_CODE and AAVMF_VARS if the script does
# not find the firmware.

set -euo pipefail

if [ $# -lt 1 ]; then
	echo "usage: $0 PIXIECORE [x86-bios|x86-uefi|arm64-uefi]..." >&2
	exit 2
fi
pixiecore=$(realpath "$1")
shift
guests=("$@")
if [ ${#guests[@]} -eq 0 ]; then
	guests=(x86-bios x86-uefi arm64-uefi)
fi

timeout=${BOOT_TEST_TIMEOUT:-300}
work=$(mktemp -d)
pids=()

cleanup() {
	for pid in "${pids[@]}"; do
		kill "$pid" 2>/dev/null || true
	done
	wait 2>/dev/null || true
	rm -rf "$work"
}
trap cleanup EXIT

find_file() {
	for f in "$@"; do
		if [ -f "$f" ]; then
			echo "$f"
			return
		fi
	done
}

qemu_share=$(dirname "$(dirname "$(command -v qemu-system-x86_64)")")/share/qemu
: "${OVMF_CODE:=$(find_file "$qemu_share/edk2-x86_64-code.fd" /usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/OVMF/OVMF_CODE.fd /usr/share/edk2/x64/OVMF_CODE.4m.fd)}"
: "${OVMF_VARS:=$(find_file "$qemu_share/edk2-i386-vars.fd" /usr/share/OVMF/OVMF_VARS_4M.fd /usr/share/OVMF/OVMF_VARS.fd /usr/share/edk2/x64/OVMF_VARS.4m.fd)}"
: "${AAVMF_CODE:=$(find_file "$qemu_share/edk2-aarch64-code.fd" /usr/share/AAVMF/AAVMF_CODE.fd /usr/share/edk2/aarch64/QEMU_CODE.fd)}"
: "${AAVMF_VARS:=$(find_file "$qemu_share/edk2-arm-vars.fd" /usr/share/AAVMF/AAVMF_VARS.fd /usr/share/edk2/aarch64/QEMU_VARS.fd)}"

accel=tcg
if [ -w /dev/kvm ]; then
	accel=kvm
fi

# A bridge with a DHCP server that gives addresses but no boot options,
# like a typical home or office network. Pixiecore adds the boot options
# as a ProxyDHCP server.
ip link set lo up
ip link add br0 type bridge
ip addr add 192.168.77.1/24 dev br0
ip link set br0 up

dnsmasq --keep-in-foreground --port=0 --user=root --interface=br0 --bind-interfaces \
	--dhcp-range=192.168.77.100,192.168.77.200,1h \
	--dhcp-leasefile="$work/leases" --pid-file="$work/dnsmasq.pid" \
	--log-dhcp --log-facility="$work/dnsmasq.log" &
pids+=($!)

head -c 4096 /dev/urandom >"$work/kernel"
head -c 4096 /dev/urandom >"$work/initrd"
ipxe_bin=$(dirname "$(realpath "$0")")/../ipxe/bin
declare -A kernels=([x86-bios]="$work/kernel" [x86-uefi]="$ipxe_bin/ipxe-x64.efi"
	[arm64-uefi]="$ipxe_bin/snp-arm64.efi")

touch "$work/pixiecore.log"

# start_pixiecore KERNEL: starts pixiecore, which boots KERNEL. Stops the
# pixiecore that the previous call started.
pixiecore_pid=
start_pixiecore() {
	if [ -n "$pixiecore_pid" ]; then
		kill "$pixiecore_pid" 2>/dev/null || true
		wait "$pixiecore_pid" 2>/dev/null || true
	fi
	"$pixiecore" boot "$1" "$work/initrd" --dhcp-no-bind --debug \
		>>"$work/pixiecore.log" 2>&1 &
	pixiecore_pid=$!
	pids+=($!)
}

# start_guest NAME MAC: starts the guest on a new tap device.
start_guest() {
	local name=$1 mac=$2 tap="tap-$1"
	ip tuntap add "$tap" mode tap
	ip link set "$tap" master br0 up
	local netdev="tap,id=n0,ifname=$tap,script=no,downscript=no"
	case $name in
	x86-bios)
		# SeaBIOS boots from the iPXE ROM of the NIC.
		qemu-system-x86_64 -accel "$accel" -m 512 -boot n \
			-netdev "$netdev" -device "virtio-net-pci,netdev=n0,mac=$mac" \
			-display none -serial "file:$work/$name.serial" &
		;;
	x86-uefi)
		# OVMF boots from the EFI iPXE ROM of the NIC.
		cp "$OVMF_VARS" "$work/$name.vars"
		qemu-system-x86_64 -accel "$accel" -m 512 -machine q35 \
			-drive "if=pflash,format=raw,unit=0,readonly=on,file=$OVMF_CODE" \
			-drive "if=pflash,format=raw,unit=1,file=$work/$name.vars" \
			-netdev "$netdev" -device "virtio-net-pci,netdev=n0,mac=$mac,bootindex=1" \
			-display none -serial "file:$work/$name.serial" &
		;;
	arm64-uefi)
		# AAVMF boots with its own network stack, because the iPXE ROM of
		# the NIC is for x86.
		cp "$AAVMF_VARS" "$work/$name.vars"
		qemu-system-aarch64 -accel tcg -machine virt -cpu cortex-a57 -m 1024 \
			-drive "if=pflash,format=raw,unit=0,readonly=on,file=$AAVMF_CODE" \
			-drive "if=pflash,format=raw,unit=1,file=$work/$name.vars" \
			-netdev "$netdev" -device "virtio-net-pci,netdev=n0,mac=$mac,romfile=,bootindex=1" \
			-display none -serial "file:$work/$name.serial" &
		;;
	*)
		echo "unknown guest $name" >&2
		exit 2
		;;
	esac
	pids+=($!)
}

# expect_log START PATTERN: waits until a line of the pixiecore log after
# line START matches PATTERN.
expect_log() {
	local deadline=$((SECONDS + timeout))
	while ! tail -n "+$(($1 + 1))" "$work/pixiecore.log" | grep -Eq "$2"; do
		if ! kill -0 "$pixiecore_pid" 2>/dev/null; then
			echo "Pixiecore stopped while waiting for: $2"
			return 1
		fi
		if [ $SECONDS -ge $deadline ]; then
			echo "Timed out waiting for: $2"
			return 1
		fi
		sleep 2
	done
}

declare -A macs=([x86-bios]=52:54:00:00:77:01 [x86-uefi]=52:54:00:00:77:02 [arm64-uefi]=52:54:00:00:77:03)

failed=()
for guest in "${guests[@]}"; do
	mac=${macs[$guest]:?unknown guest $guest}
	echo "=== $guest ($mac)"
	start=$(wc -l <"$work/pixiecore.log")
	start_pixiecore "${kernels[$guest]}"
	start_guest "$guest" "$mac"
	if expect_log "$start" '\[TFTP\] Sent ' &&
		expect_log "$start" 'HTTP.*Sent file "initrd-0"'; then
		echo "PASS: $guest loaded iPXE over TFTP and fetched its kernel and initrd"
	else
		echo "FAIL: $guest"
		failed+=("$guest")
		echo "--- serial console of $guest"
		tail -n 40 "$work/$guest.serial" || true
	fi
	kill "${pids[-1]}" 2>/dev/null || true
done

if [ ${#failed[@]} -ne 0 ]; then
	echo "--- pixiecore log"
	cat "$work/pixiecore.log"
	echo "--- dnsmasq log"
	cat "$work/dnsmasq.log" || true
	echo "Failed: ${failed[*]}"
	exit 1
fi
echo "All guests passed"
