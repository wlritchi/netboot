# Toolchain for the reproducible binary builds.
#
# The base image is pinned by digest. The extra packages come from the
# Debian snapshot that the base image was made from (see the comments in
# /etc/apt/sources.list.d/debian.sources), so a rebuild of this image
# installs the same package versions. When you change the digest, set
# DEBIAN_SNAPSHOT to the snapshot of the new base image.
FROM gcc:16@sha256:05005d4d1cb504925eb8241930b9fb8c8ade4b09d031b14943781391d6086cde

ARG DEBIAN_SNAPSHOT=20261123T000000Z

RUN sed -i \
        -e "s|^URIs: http://deb.debian.org/debian-security\$|URIs: http://snapshot.debian.org/archive/debian-security/${DEBIAN_SNAPSHOT}|" \
        -e "s|^URIs: http://deb.debian.org/debian\$|URIs: http://snapshot.debian.org/archive/debian/${DEBIAN_SNAPSHOT}|" \
        /etc/apt/sources.list.d/debian.sources \
    && apt-get -o Acquire::Check-Valid-Until=false update \
    && apt-get install -y --no-install-recommends \
        acpica-tools \
        crossbuild-essential-arm64 \
        python-is-python3 \
        python3 \
        uuid-dev \
    && rm -rf /var/lib/apt/lists/*

# The builds run as the host user, who does not own the bind-mounted
# source tree inside the container.
RUN git config --system --add safe.directory '*'
