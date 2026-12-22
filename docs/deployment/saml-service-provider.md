# Register a SAML Service Provider

Use this guide to connect a SAML Service Provider (SP) to a deployed bridge.
The bridge acts as the SAML Identity Provider (IdP), and PostgreSQL stores the
SP registration.

## Gather the SP Details

From the SP's SAML configuration or metadata, obtain:

- **SP Entity ID**: the exact `entityID` value. It identifies the SP and is
  not necessarily a URL.
- **Assertion Consumer Service (ACS) URL**: the exact endpoint that receives
  SAML responses.
- **ACS binding**: usually HTTP-POST. The bridge supports HTTP-POST and
  HTTP-Redirect.

The bridge does not import SP metadata automatically. Register these values
exactly as given by the SP. Use HTTPS for production ACS URLs.

### Example: AWS SP Metadata

For the metadata supplied for the AWS SP, register these exact values:

| Setting | Metadata value |
| --- | --- |
| SP Entity ID | `https://eu-west-1.signin.aws.amazon.com/platform/saml/d-936785f20f` |
| ACS URL | `https://eu-west-1.signin.aws/platform/saml/acs/4455422d9f1f89dc-9ba1-4fdf-bfd5-44a2e75087da` |
| ACS binding | `urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST` |
| NameID format | `urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress` |
| AuthnRequests signed | No (`AuthnRequestsSigned="false"`) |
| Assertions signed | Yes (`WantAssertionsSigned="true"`) |

Use the Entity ID and ACS URL exactly as published; in particular, do not
derive the ACS URL from the Entity ID. The bridge can accept unsigned
AuthnRequests, which matches this metadata. The bridge's SP registration has
no per-SP request-signing certificate field, so do not configure this SP to
sign AuthnRequests unless that capability is separately implemented and
tested.

Configure an emailAddress NameID by creating `aws-sp-mapping.json` in the
deployment checkout:

```json
{
  "nameid_format": "emailAddress"
}
```

The bridge resolves this NameID from the authenticated user's OIDC `email`
claim. Ensure the identity provider supplies a non-empty email claim for each
user. The metadata does not state which SAML attributes the application needs;
confirm any additional attribute requirements in the AWS service's SP
configuration and add mappings only if required.

## Provide the Bridge IdP Metadata to the SP

The bridge publishes IdP metadata at:

```text
https://saml.example.com/saml/metadata
```

Replace `saml.example.com` with the external hostname configured as
`SAML_PROVIDER_BRIDGE_BASE_URL`. Give this URL to the SP administrator and
configure the SP to trust the IdP metadata. If the SP cannot import metadata,
use the metadata to configure the IdP Entity ID, SSO URL, binding, and signing
certificate:

- IdP Entity ID: the `entityID` in the bridge metadata.
- SSO URL: `https://saml.example.com/saml/sso`.
- SSO binding: HTTP-Redirect or HTTP-POST, as supported by the SP.
- Signing certificate: the public certificate in the bridge metadata.

The bridge signing certificate is separate from the HTTPS certificate on the
reverse proxy. The SP must trust the bridge's SAML signing certificate. Keep
the bridge metadata and SSO endpoint reachable through the HTTPS ingress.
The `/saml/callback` endpoint must also remain reachable for the OIDC return
flow.

## Register the SP

Run the registration command from the deployment checkout after the production
Compose stack is running and database migrations have completed. Replace the
example Entity ID and ACS URL with the exact values from the SP:

```sh
docker compose --env-file .env -f docker-compose.prod.yml run --rm --no-deps bridge \
  service-provider create \
  --entity-id 'https://app.example.com/saml/metadata' \
  --acs-url 'https://app.example.com/saml/acs' \
  --acs-binding 'urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST'
```

The default ACS binding is HTTP-POST, so `--acs-binding` can be omitted when
that is the binding specified by the SP. For HTTP-Redirect, use
`urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect`.

To check the registration, list the SPs stored in the production database:

```sh
docker compose --env-file .env -f docker-compose.prod.yml run --rm --no-deps bridge \
  service-provider list
```

The command uses the Compose service's database and OIDC configuration. Keep
the deployment `.env` file private. Do not put the SP's Entity ID or ACS URL
in the environment file; they are registration data, not deployment
credentials.

If the SP requires specific NameID or SAML attribute values, provide an
attribute-mapping JSON file when registering it with
`--attribute-mapping-file`. When using the Compose command, mount that file
read-only into the one-shot container, for example with
`--volume ./sp-mapping.json:/run/sp-mapping.json:ro`, and pass
`/run/sp-mapping.json` to `--attribute-mapping-file`. See
[per-SP attribute mapping](../authentication-flow/authentication-flow.md#per-sp-attribute-mapping)
for the supported JSON fields.

For the AWS metadata above, register the SP with its emailAddress NameID
mapping using:

```sh
docker compose --env-file .env -f docker-compose.prod.yml run --rm --no-deps \
  --volume ./aws-sp-mapping.json:/run/aws-sp-mapping.json:ro \
  bridge service-provider create \
  --entity-id 'https://eu-west-1.signin.aws.amazon.com/platform/saml/d-936785f20f' \
  --acs-url 'https://eu-west-1.signin.aws/platform/saml/acs/4455422d9f1f89dc-9ba1-4fdf-bfd5-44a2e75087da' \
  --acs-binding 'urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST' \
  --attribute-mapping-file /run/aws-sp-mapping.json
```

## Complete the SP Configuration and Test

In the SP configuration, set the bridge as its IdP using the metadata URL or
the IdP details above. Confirm that the SP uses the registered Entity ID and
ACS URL, then initiate a login from the SP. The expected flow is:

1. The SP sends an AuthnRequest to the bridge's `/saml/sso` endpoint.
2. The bridge authenticates the user through the configured OIDC provider.
3. The bridge sends a signed SAML response to the registered ACS URL.
4. The SP validates the response and establishes the user's session.

The bridge registration contains the SP Entity ID, ACS URL, and ACS binding;
it does not have a per-SP signing-certificate field. The bridge's own SAML
signing certificate is the certificate the SP must trust. If an SP requires
signed AuthnRequests, confirm that its signing requirements are compatible
with the bridge before enabling them.

Because the SP metadata requests signed assertions, verify during testing
that the assertion signature validates against the bridge signing certificate
published in IdP metadata. The bridge signs SAML assertions with its configured
SAML signing key; do not confuse this certificate with the HTTPS certificate
on the ingress.

If login fails, verify that the AuthnRequest issuer exactly matches the
registered SP Entity ID, the ACS URL and binding match the SP configuration,
and the SP trusts the current bridge signing certificate. Keep `/admin/*`,
`/metrics`, `/healthz`, and `/readyz` restricted to trusted management or
monitoring networks; do not expose the admin API as part of the SAML
integration.
