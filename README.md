<p align="center"><img src="web/public/icon.svg" alt="" width="96"></p>

<h1 align="center">kipitspend</h1>

<p align="center">
  <b>Self-hosted money tracker that stays small.</b><br>
  What goes out, what comes in, where the month went: from a phone or a desktop.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#kubernetes">Kubernetes</a> ·
  <a href="docs/design.md">Design</a>
</p>

One Go binary with SQLite and the React app embedded, installed as a PWA on phones and desktops. Each person's money
is theirs alone: no admin page lists or reads it. Invite-only unless you open registration, English and French.
Part of [kipit-labs](https://github.com/kipit-labs).

**Status: phase 1.** Entries (expenses and income, in any currency with the rate kept, converted to your home
currency), categories, an overview of the month, monthly budgets, recurring entries (made on their dates in your
time zone), payment methods, CSV export and import (columns remembered per bank, duplicates skipped, categories
guessed from your past notes), and the settings. Groups and trip planning with friends come in phase 2; see
[docs/design.md](docs/design.md).

## Quick start

```sh
docker compose up --build
docker compose logs kipitspend | grep setup_token
```

Open http://localhost:8080, paste the setup token and create the admin account. Admin pages need a second factor:
set `KIPITSPEND_SECRET_KEY` for authenticator apps, or use a passkey. Invite people from **Members and invites**:
each invite is a link that works once, for 7 days. Set `KIPITSPEND_REGISTRATION_ENABLED=true` to let anyone sign up.

For development, run `make dev-api` and `make dev-web` side by side, then open http://localhost:5173 (Vite proxies
`/api` to the Go server on :8080). The setup token is in the `make dev-api` output.

## Configuration

Environment variables, all optional:

| Variable | Default | What |
|---|---|---|
| `KIPITSPEND_ADDR` | `:8080` | Listen address for the app and API. |
| `KIPITSPEND_DATA_DIR` | `/data` | Holds `kipitspend.db`. Local disk only, never NFS/SMB. |
| `KIPITSPEND_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `KIPITSPEND_APP_URL` | `http://localhost:<port>` | Public URL, used in invite links. Passkeys are bound to its host name: they need HTTPS (or localhost). |
| `KIPITSPEND_COOKIE_SECURE` | `true` with an `https://` app URL | Secure `__Host-` session cookie and HSTS. Set `false` only to test over plain HTTP. |
| `KIPITSPEND_REGISTRATION_ENABLED` | `false` | `true` lets anyone create an account once the admin exists; invites work either way. |
| `KIPITSPEND_SETUP_TOKEN` | random | Token required to create the first admin, instead of the one printed in the logs. |
| `KIPITSPEND_SECRET_KEY` | none | Any long random string, sealing the authenticator apps' keys in the database. Keep it: changing it breaks the authenticator apps turned on. |
| `KIPITSPEND_REAL_IP_HEADER` | none | Header a reverse proxy puts the client IP in (`CF-Connecting-IP`, `X-Forwarded-For`). Needs `KIPITSPEND_TRUSTED_PROXIES`. |
| `KIPITSPEND_TRUSTED_PROXIES` | none | Comma-separated CIDRs or IPs allowed to set that header. |
| `KIPITSPEND_SMTP_HOST` | none | The SMTP server: invites are emailed and "Forgot password?" mails a reset link. Unset, no email at all. |
| `KIPITSPEND_SMTP_PORT`, `KIPITSPEND_SMTP_SECURITY` | `587`, `starttls` | `starttls`, `tls` or `none` (a relay on the same network, never with a password). |
| `KIPITSPEND_SMTP_USERNAME`, `KIPITSPEND_SMTP_PASSWORD` | none | The sign-in, if the server wants one. |
| `KIPITSPEND_SMTP_FROM` | none | The sender, e.g. `kipitspend <spend@example.com>`; required with a host. |
| `KIPITSPEND_OIDC_ISSUER` | none | An OpenID Connect provider to sign in at, e.g. kipitid's `https://id.example.com`. |
| `KIPITSPEND_OIDC_CLIENT_ID`, `KIPITSPEND_OIDC_CLIENT_SECRET` | none | kipitspend's client at the provider. Register `<APP_URL>/api/auth/oidc/callback` as its redirect URI, `<APP_URL>/` as its post-logout one and, at kipitid, `<APP_URL>/api/kipitid/poke` as its poke URL. |
| `KIPITSPEND_LOCAL_LOGIN` | `true` | `false` makes the provider the only way in. Needs an issuer. |

**Accounts** (sign-in, invites, passkeys, authenticator apps, sessions, members) are kipitid's shared accounts module,
as in every kipit app. Connected to kipitid, a person's name, language, bans, sign-outs and deletion come from it;
deleting an account deletes all its money data.

**Backups:** stop the pod or copy `kipitspend.db` with `sqlite3 kipitspend.db ".backup out.db"`; an export of
your own entries is one button on **Import and export**.

## Kubernetes

One replica (SQLite: never two pods on the same file), a volume on local storage, a probe on `/healthz`. Behind an
ingress that terminates TLS, set the app URL to the HTTPS one.

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: kipitspend
stringData:
  KIPITSPEND_SECRET_KEY: change-me-to-a-long-random-string
  KIPITSPEND_SETUP_TOKEN: change-me-too
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: kipitspend-data
spec:
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 1Gi
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: kipitspend
spec:
  replicas: 1
  serviceName: kipitspend
  selector:
    matchLabels: { app: kipitspend }
  template:
    metadata:
      labels: { app: kipitspend }
    spec:
      securityContext:
        runAsNonRoot: true
        fsGroup: 65532
      containers:
        - name: kipitspend
          image: ghcr.io/kipit-labs/kipitspend:0.1.0
          ports:
            - containerPort: 8080
          env:
            - name: KIPITSPEND_APP_URL
              value: https://spend.example.com
            - name: KIPITSPEND_REAL_IP_HEADER
              value: X-Forwarded-For
            - name: KIPITSPEND_TRUSTED_PROXIES
              value: 10.0.0.0/8
          envFrom:
            - secretRef: { name: kipitspend }
          volumeMounts:
            - { name: data, mountPath: /data }
            - { name: tmp, mountPath: /tmp } # SQLite's temporary files, with a read-only root
          readinessProbe:
            httpGet: { path: /healthz, port: 8080 }
          livenessProbe:
            httpGet: { path: /healthz, port: 8080 }
            periodSeconds: 30
          resources:
            requests: { memory: 32Mi, cpu: 10m }
            limits: { memory: 128Mi }
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities: { drop: [ALL] }
      volumes:
        - name: data
          persistentVolumeClaim: { claimName: kipitspend-data }
        - name: tmp
          emptyDir: {}
---
apiVersion: v1
kind: Service
metadata:
  name: kipitspend
spec:
  selector: { app: kipitspend }
  ports:
    - port: 80
      targetPort: 8080
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: kipitspend
spec:
  rules:
    - host: spend.example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service: { name: kipitspend, port: { number: 80 } }
  tls:
    - hosts: [spend.example.com]
      secretName: kipitspend-tls
```

The pod takes about 20 MiB at rest and under 40 MiB with 100 000 entries (`make bench-memory`); the limit leaves room
for imports.

## Development

`make test`, `make lint`, `make build` (binary in `bin/`), `make docker`. `make cover` runs every Go test with the race
detector and fails under `COVERAGE_FLOOR`; CI runs it. The journeys in `cmd/kipitspend/journey*_test.go` drive the
real wiring over HTTP on a fresh SQLite database, and `routes_test.go` lists who may call each route. `make e2e`
builds the app and runs the UI tests (`web/e2e`) with Playwright in its Docker image: WebKit at iPhone size and
desktop Chromium, on the real binary and a fresh database. `make bench-memory` measures the server's RSS at rest,
importing 5 000 rows and with 100 000 entries. Rules for contributors (and Claude) are in [CLAUDE.md](CLAUDE.md).

## License

MIT.
