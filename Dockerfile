FROM --platform=$BUILDPLATFORM golang:1.26 AS builder

WORKDIR /src

ARG TARGETOS
ARG TARGETARCH

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -o /out/identity-saml-provider ./cmd/identity-saml-provider

FROM redhat/ubi10-minimal:latest

RUN microdnf install -y ca-certificates curl-minimal \
    && microdnf clean all \
    && mkdir -p /run/saml

COPY --from=builder /out/identity-saml-provider /usr/local/bin/identity-saml-provider

USER 10001:10001

EXPOSE 8082

ENTRYPOINT ["/usr/local/bin/identity-saml-provider"]
CMD ["serve"]
