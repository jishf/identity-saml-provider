# Production Docker Compose Deployment

This deployment runs the SAML bridge and its PostgreSQL database only.
PocketID is an external OIDC provider and is not installed or managed by this
Compose project. The existing development workflow remains in
[the development Compose file](../../docker-compose.dev.yml).

## Prerequisites

- Docker Engine with Docker Compose v2.
- Docker builds enabled. Compose builds the bridge image from this checkout
  using the repository's [Dockerfile](../../Dockerfile).
- A reachable PocketID HTTPS issuer and a confidential OIDC client configured
  for authorization-code flow.
- A publicly trusted SAML signing certificate and its private key. Do not use
  development certificates for production.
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

Copy the example environment file and edit it:

```sh
cp .env.example .env
chmod 600 .env
```

Set the bridge's external URL, PocketID issuer and client credentials,
PostgreSQL database/user/password, and paths for the SAML certificate and key.
The `*_SOURCE` paths are on the Docker host; the `*_PATH` values are the
corresponding paths mounted inside the bridge container. The example uses
`./secrets/bridge.crt` and `./secrets/bridge.key`; create that directory and
put your production certificate and key there. The mounts are read-only.
The image runs as UID/GID `10001`; make the private key readable by that
container user without making it broadly readable on the host.
Quote `.env` values containing spaces, `#`, or `$`; a long random hexadecimal
database password avoids Compose interpolation and parsing surprises.

Compose secrets are not used because the application and migration CLI consume
environment variables, not secret-file paths. The `.env` file is ignored by
Git, but it is plaintext on disk, and container environment values can be
inspected by Docker administrators. Restrict host access to both `.env` and
the private key, and use your deployment platform's secret manager if these
tradeoffs are not acceptable.

## Start the Stack

Validate the resolved Compose configuration, build the bridge image from this
checkout, then start the services:

```sh
docker compose -f docker-compose.prod.yml config --quiet
docker compose -f docker-compose.prod.yml build bridge
docker compose -f docker-compose.prod.yml up -d --wait
```

The build is multi-stage: it compiles with Go 1.26 and copies the binary into
a Red Hat UBI 10 minimal runtime image. The local image is tagged
`identity-saml-provider:local` by default.

PostgreSQL stores its data in the named `postgres-data` volume and is not
published to a host port. Its health check gates migration startup. The
one-shot `migrate` service runs the embedded Goose migrations using the
configured database settings; the bridge starts only after that service exits
successfully. It is not run once per bridge replica. A migration failure
prevents the bridge from starting; inspect it with
`docker compose -f docker-compose.prod.yml logs migrate`.

The bridge has a readiness health check against `/readyz`. Its HTTP server
listens on port `8082`; the default host binding is only
`127.0.0.1:8082`, not a public interface. For a source update, rebuild the
image and recreate the migration and bridge services so the one-shot migration
is applied before the bridge:

```sh
docker compose -f docker-compose.prod.yml build bridge
docker compose -f docker-compose.prod.yml up -d --wait --force-recreate migrate bridge
```

For deployment to a different host, set `BRIDGE_IMAGE` to a tag in a registry
you control, authenticate with that registry, then build and push from this
checkout:

```sh
docker compose -f docker-compose.prod.yml build bridge
docker compose -f docker-compose.prod.yml push bridge
```

Set the same `BRIDGE_IMAGE` on the deployment host and pull it there before
starting Compose. Do not put registry credentials in `.env`.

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

Expose only the SAML endpoints needed by service providers. Keep
`/admin/*`, `/metrics`, `/healthz`, and `/readyz` restricted to trusted
management or monitoring networks; the admin API is not an authentication
boundary. Continue to verify PocketID's HTTPS certificate using the system
trust store (or configure a trusted CA using the existing application
setting).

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
