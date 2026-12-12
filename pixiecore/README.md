# Pixiecore

Pixiecore is an tool to manage network booting of machines. It can be used
for simple single shot network boots, or as a building block of machine
management infrastructure.

[![license](https://img.shields.io/github/license/wlritchi/netboot.svg)](../LICENSE) ![api](https://img.shields.io/badge/api-unstable-red.svg) ![cli](https://img.shields.io/badge/cli-stable-green.svg) [![cli](https://img.shields.io/badge/godoc-reference-blue.svg)](https://pkg.go.dev/github.com/wlritchi/netboot/pixiecore)

## TL;DR

    pixiecore quick xyz --dhcp-no-bind

Then try to boot another machine from the same network.

## Why?

Booting a Linux system over the network is quite tedious. You have to
set up a TFTP server, reconfigure your DHCP server to recognize PXE
clients, and send them the right set of magical options to get them to
boot, often fighting rubbish PXE ROM implementations.

Pixiecore aims to simplify this process, by packing the whole process
into a single binary that can cooperate with your network's existing
DHCP server. You don't need to reconfigure anything else in the
network.

If you're curious about the whole process that Pixiecore manages, you
can read the details in [README.booting](README.booting.md).

## Installation

You can install Pixiecore with `go install`, or build a container
image from this repository.

### Go install

Build the latest Pixiecore via `go install`:

```shell
go install github.com/wlritchi/netboot/cmd/pixiecore@latest
```

### Container images

To build a Docker image, run this from the root of the repository:

```shell
docker build -f dockerfiles/pixiecore/Dockerfile -t pixiecore \
  --build-arg VERSION="$(git describe --tags --always --dirty)" .
```

The build context excludes `.git`, so `VERSION` sets the version that
the image reports. Without it, the image reports `(devel)`.

## Using Pixiecore in static mode ("I just want to boot a machine")

Run the pixiecore binary, passing it a kernel and initrd, and
optionally some extra kernel commandline arguments. For example,
here's how you make all machines in your network netboot into the
alpha release of CoreOS, with automatic login:

```shell
sudo pixiecore boot \
  https://alpha.release.core-os.net/amd64-usr/current/coreos_production_pxe.vmlinuz \
  https://alpha.release.core-os.net/amd64-usr/current/coreos_production_pxe_image.cpio.gz \
  --cmdline='coreos.autologin'
```

That's it! Any machine that tries to boot from the network will now
boot into CoreOS.

That's a bit slow to boot, because Pixiecore is refetching the images
from core-os.net each time a machine tries to boot. We can also
download the files and use those:

```shell
wget https://alpha.release.core-os.net/amd64-usr/current/coreos_production_pxe.vmlinuz
wget https://alpha.release.core-os.net/amd64-usr/current/coreos_production_pxe_image.cpio.gz
sudo pixiecore boot \
  coreos_production_pxe.vmlinuz \
  coreos_production_pxe_image.cpio.gz \
  --cmdline='coreos.autologin'
```

Sometimes, you want to give extra files to the booting OS. For
example, CoreOS lets you pass a Cloud Init file via the
`cloud-config-url` kernel commandline parameter. That's fine if you
have a URL, but what if you have a local file?

For this, Pixiecore lets you specify that you want an additional file
served over HTTP to the booting OS, via a template function. Let's
grab a [cloud-config.yml](https://goo.gl/7HzZf2) that sets the
hostname to `pixiecore-test`, and serve it:

```shell
wget -O my-cloud-config.yml https://goo.gl/7HzZf2
sudo pixiecore boot \
  coreos_production_pxe.vmlinuz \
  coreos_production_pxe_image.cpio.gz \
  --cmdline='coreos.autologin cloud-config-url={{ ID "./my-cloud-config.yml" }}'
```

Pixiecore will transform the template invocation into a URL that, when
fetched, serves `my-cloud-config.yml`. Similarly to the kernel and
initrd arguments, you can also pass a URL to the `ID` template
function.

To put facts about the booting machine in the commandline, use
[iPXE settings](https://ipxe.org/cfg). Pixiecore boots the kernel
from an iPXE script, and iPXE expands `${...}` settings in the
commandline before it boots the kernel. For example, this gives the
kernel the MAC address and IP address of the boot interface:

```shell
sudo pixiecore boot vmlinuz initrd.img \
  --cmdline='BOOTIF=01-${mac:hexhyp} myip=${ip}'
```

Use single quotes, so that your shell does not expand `${...}`
itself. This also works for commandlines from an API server.

## ARM64 and Raspberry Pi 4

Pixiecore also boots ARM64 UEFI machines (PXE client architectures 11
and 19) with its ARM64 iPXE binary. To use a different binary, give
`--ipxe-arm64`.

Pixiecore can also boot a Raspberry Pi 4 whose bootloader EEPROM has
network boot in its `BOOT_ORDER`. Pixiecore identifies the Pi by its
MAC address and sends it, over TFTP, the Raspberry Pi GPU firmware, a
`config.txt` and `RPI_EFI.fd`, a UEFI firmware built from TianoCore
EDK2. That UEFI firmware then boots iPXE over the network, the same as
any other ARM64 UEFI machine. Your Booter receives the ARM64
architecture for the Pi, so give it an arm64 kernel and initrd. The
UEFI firmware gives the kernel both ACPI tables and a DeviceTree.

## Pixiecore in API mode

Think of Pixiecore in API mode as a "PXE to HTTP" translator. Whenever
Pixiecore sees a machine trying to netboot, it will ask a remote HTTP
API (which you implement) what to do. The API server can tell
Pixiecore to ignore the machine, or tell it to boot into a given
kernel/initrd/commandline.

Effectively, Pixiecore in API mode lets you pretend that your machines
speak a simple JSON protocol when trying to netboot. This makes it
_far_ easier to play with netbooting in your own software.

To start Pixiecore in API mode, pass it the URL of your API endpoint:

```shell
sudo pixiecore api https://foo.example/pixiecore
```

The endpoint you provide must implement the Pixiecore boot API, as
described in the [API spec](README.api.md).

You can find a sample API server implementation in the `api-example`
subdirectory. The code is not production-grade, but gives a short
illustration of how the protocol works by reimplementing a subset of
Pixiecore's static mode as an API server.

## Version

Pixiecore logs its version when it starts. Its HTTP server (the
`--port` flag) also gives the version at `/version`, for example
`{"version":"v0.0.0-20261211230656-7c432d97b997"}`.

## Running in containers

Because Pixiecore needs to listen for DHCP traffic, it has to run with
access to the host's networking stack. Use the `--net=host` commandline
flag to do this. The example uses the image from
[Container images](#container-images).

```shell
sudo docker run \
  --net=host \
  -v .:/image \
  pixiecore \
    boot /image/coreos_production_pxe.vmlinuz /image/coreos_production_pxe_image.cpio.gz
```

## Demos and users

Pixiecore was used alongside
[waitron](https://github.com/jhaals/waitron) in a
[presentation](https://youtu.be/QyGHZ2HCwqY?t=440) at the OpenStack
summit in 2016.

If you use Pixiecore, we'd love to hear about it, and know more about
how you're using it. You can open a pull request to be added to this
list, file an issue for me to add you, or just email me at
dave(at)natulte.net if you'd like to give feedback privately.

- [waitron](https://github.com/jhaals/waitron) uses Pixiecore to
  manage automated server installation based on machine templates.
