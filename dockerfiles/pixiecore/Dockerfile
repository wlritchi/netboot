# Build from the repository root:
#   docker build -f dockerfiles/pixiecore/Dockerfile -t pixiecore \
#     --build-arg VERSION="$(git describe --tags --always --dirty)" .
# The build context has no .git, so VERSION is the only source of the
# version that /version reports.

FROM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -X github.com/wlritchi/netboot/version.Version=${VERSION}" \
    -o /pixiecore ./cmd/pixiecore

FROM gcr.io/distroless/static-debian13@sha256:4c2cd1dee442c9a99924a378c7c126fac8fef14771579ef567c3f2bdd7a5122a

COPY --from=build /pixiecore /pixiecore
ENTRYPOINT ["/pixiecore"]
