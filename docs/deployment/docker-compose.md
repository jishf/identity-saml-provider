# Production Docker Compose Deployment

This deployment runs the SAML bridge and its PostgreSQL database only.
PocketID is an external OIDC provider and is not installed or managed by this
Compose project. The existing development workflow remains in
[the development Compose file](../../docker-compose.dev.yml).
For SP registration after deployment, see
[Register a SAML Service Provider](saml-service-provider.md).

## Prerequisites

- Docker Engine with Docker Compose v2 and Docker Buildx.
- A Docker Hub account that can push to `jishf/bridge`.
- A reachable PocketID HTTPS issuer and a confidential OIDC client configured
  for authorization-code flow.
- A production SAML signing certificate and matching private key accepted by
  your service providers. Do not use development certificates for production.
- A DNS name and HTTPS reverse proxy or other ingress for the bridge.

The bridge discovers OIDC endpoints from the configured issuer's discovery
metadata. Set `SAML_PROVIDER_OIDC_ISSUER_URL` to the issuer value reported by
PocketID metadata; do not append or hardcode authorization, token, or JWKS
endpoint paths.

## Configure PocketID and the Bridge

Create a confidential OIDC client in PocketID. Enable the authorization-code
grant and allow the scopes `openid`, `email`, and `profile`. Register this
exact redirect URI, replacing the hostname with the external bridge URL:

```text
https://saml.example.com/saml/callback
```

The callback is the configured `SAML_PROVIDER_BRIDGE_BASE_URL` followed by
`/saml/callback`. Use an HTTPS base URL without a trailing slash. The bridge
validates the discovered issuer, ID-token signature, audience and expiry, plus
the OIDC state and nonce; do not disable those checks or TLS verification.

## Prepare the SAML Signing Certificate

Use a PEM-encoded X.509 certificate and its matching PEM-encoded RSA private
key. The bridge rejects non-RSA keys. This is the SAML assertion-signing
certificate, not the HTTPS certificate installed on the reverse proxy. SAML
trust is established through the service-provider configuration or metadata;
the signing certificate does not need to chain to a public Web PKI authority.
Use a certificate from your organization's PKI or generate a self-signed
signing certificate. In either case, provide the public certificate to your
SAML service providers and configure them to trust it.

To generate a self-signed RSA certificate and key with OpenSSL, run this from
the repository root. It creates a one-year certificate; renew it before it
expires and coordinate certificate changes with your service providers:

```sh
mkdir -p secrets
chmod 700 secrets
umask 077
openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 365 \
  -keyout secrets/bridge.key \
  -out secrets/bridge.crt \
  -subj "/CN=saml.example.com" \
  -addext "basicConstraints=critical,CA:FALSE" \
  -addext "keyUsage=critical,digitalSignature"
sudo chown 10001:10001 secrets/bridge.key
sudo chmod 0400 secrets/bridge.key
chmod 0644 secrets/bridge.crt
```

OpenSSL creates an unencrypted private key so the bridge can load it without
prompting; keep its file permissions restrictive. If using a certificate and
key issued by your organization instead, place them in the deployment
checkout with these permissions:

```sh
mkdir -p secrets
chmod 700 secrets
install -m 0644 /path/to/bridge.crt secrets/bridge.crt
sudo install -o 10001 -g 10001 -m 0400 /path/to/bridge.key secrets/bridge.key
```

The private key is mounted read-only into the bridge container and must be
readable by its UID `10001`. If Docker uses rootless mode or user-namespace
remapping, set ownership to the host UID that maps to container UID `10001`.
Do not make the key world-readable, add it to the image, or commit it to Git.

Copy the example environment file and edit it:

```sh
cp .env.example .env
chmod 600 .env
```

Set the bridge's external URL, PocketID issuer and client credentials,
PostgreSQL database/user/password, and image tag. Set the certificate paths as
follows (these values can be added to `.env`):

```dotenv
BRIDGE_IMAGE=jishf/bridge:v1.2.3
SAML_PROVIDER_CERT_SOURCE=./secrets/bridge.crt
SAML_PROVIDER_CERT_PATH=/run/saml/bridge.crt
SAML_PROVIDER_KEY_SOURCE=./secrets/bridge.key
SAML_PROVIDER_KEY_PATH=/run/saml/bridge.key
```

Replace `v1.2.3` with the tag you publish. The `*_SOURCE` values identify files
on the Docker host; the `*_PATH` values are their read-only mount locations
inside the bridge container. Compose requires both host files to exist. The
application checks that the certificate and RSA private key match when it
starts.

The production Compose service requires HTTP Basic Authentication credentials
for the admin API and `/metrics`. Add `SAML_PROVIDER_ADMIN_USERNAME` and
`SAML_PROVIDER_ADMIN_PASSWORD` to `.env`; generate a strong password with
`openssl rand -hex 32`. Use the same credentials when calling the `/admin/*`
endpoints or scraping `/metrics`. Basic Authentication is only secure over
HTTPS, so access the public endpoint through the HTTPS ingress and keep `.env`
protected. For other deployments, set both variables to enable authentication;
if omitted, the admin API and `/metrics` remain unauthenticated and the
application logs a warning.

Quote `.env` values containing spaces, `#`, or `$`; a long random hexadecimal
database password avoids Compose interpolation and parsing surprises.

Compose secrets are not used because the application and migration CLI consume
environment variables, not secret-file paths. The `.env` file is ignored by
Git, but it is plaintext on disk, and container environment values can be
inspected by Docker administrators. Restrict host access to both `.env` and
the private key, and use your deployment platform's secret manager if these
tradeoffs are not acceptable.

## Build and Publish the Multi-Platform Image

Run these commands from the repository root. Create and select a Buildx
builder once, then confirm it is ready:

```sh
docker buildx create --name bridge-multiarch --driver docker-container --use
docker buildx inspect --bootstrap
```

If you already created that builder, select it with
`docker buildx use bridge-multiarch` instead. Log in to Docker Hub, then build
and push one multi-platform image tag:

```sh
docker login --username jishf
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --tag jishf/bridge:v1.2.3 \
  --push .
```

Use the same immutable version tag in `.env` as `BRIDGE_IMAGE`. Buildx
publishes a multi-platform manifest, so Docker pulls the matching `linux/amd64`
or `linux/arm64` image for the deployment host. The Dockerfile cross-compiles
the Go binary for each target architecture and uses the corresponding UBI 10
runtime image.

## Deploy with Docker Compose

On the deployment host, configure `.env` and install the certificate/key as
described above. Validate the Compose configuration, pull the published image,
then start the stack:

```sh
docker compose --env-file .env -f docker-compose.prod.yml config --quiet
docker compose --env-file .env -f docker-compose.prod.yml pull
docker compose --env-file .env -f docker-compose.prod.yml up -d --wait --no-build
```

PostgreSQL stores its data in the named `postgres-data` volume and is not
published to a host port. Its health check gates migration startup. The
one-shot `migrate` service runs the embedded Goose migrations using the
configured database settings; the bridge starts only after that service exits
successfully. It is not run once per bridge replica. A migration failure
prevents the bridge from starting; inspect it with
`docker compose -f docker-compose.prod.yml logs migrate`.

The bridge has a readiness health check against `/readyz`. Its HTTP server
listens on port `8082`; the default host binding is only
`127.0.0.1:8082`, not a public interface. For an upgrade, publish a new image
tag, update `BRIDGE_IMAGE` in `.env`, then pull and recreate the services so
the one-shot migration runs using the new image before the bridge:

```sh
docker compose --env-file .env -f docker-compose.prod.yml pull
docker compose --env-file .env -f docker-compose.prod.yml up -d --wait --no-build --force-recreate migrate bridge
```

Do not put Docker Hub credentials in `.env`.

## Ingress and TLS

Terminate public TLS at the reverse proxy or deployment ingress, and set
`SAML_PROVIDER_BRIDGE_BASE_URL` to the externally visible HTTPS URL. The
bridge-to-proxy connection is HTTP. The default loopback-only host binding
lets a host-based proxy forward to `http://127.0.0.1:8082`.

For a proxy running in another Compose project, attach it to the network
created by this stack:

```yaml
networks:
  saml-bridge:
    external: true
    name: identity-saml-provider-ingress
```

Add `saml-bridge` to the proxy service's networks and forward requests to
`http://bridge:8082`. The bridge also needs outbound access to PocketID over
HTTPS for OIDC discovery and token exchange. PostgreSQL is isolated on a
separate internal Docker network and has no published port.

Expose only the SAML endpoints and OIDC callback needed by service providers
and users. Keep `/admin/*`, `/metrics`, `/healthz`, and `/readyz` restricted to
trusted management or monitoring networks. The admin API uses one shared
Basic Authentication credential and has no per-user roles. Continue to verify
PocketID's HTTPS certificate using the system trust store (or configure a
trusted CA using the existing application setting).

## Teardown and Backups

Stop and remove the containers while preserving database data:

```sh
docker compose -f docker-compose.prod.yml down
```

Back up PostgreSQL regularly with `pg_dump` or an equivalent database backup
process, and protect the resulting backup as sensitive data. Removing the
named volume is destructive:

```sh
docker compose -f docker-compose.prod.yml down -v
```

Do not use `down -v` unless you intend to delete the database. Back up the
database before upgrades, and test restore procedures separately.
