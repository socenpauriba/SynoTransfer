FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOTELEMETRY=off
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . ./
RUN go run ./cmd/source
ARG TARGETOS TARGETARCH
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -buildvcs=false -o /synotransfer .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /synotransfer /synotransfer
COPY --from=build /src/synotransfer-source.tar.gz /synotransfer-source.tar.gz
COPY --from=build /src/LICENSE /LICENSE
COPY --from=build /src/licenses /licenses
ENV ST_CONFIG=/run/synotransfer/config.local.json GOMEMLIMIT=384MiB
USER 10001:10001
EXPOSE 8480 8481
ENTRYPOINT ["/synotransfer"]
CMD ["serve"]
