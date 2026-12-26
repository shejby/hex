# Nginx deployment (optional)

HEX does not require Nginx. The Go service remains bound to loopback at
`127.0.0.1:8080`; Nginx serves the static UI and proxies API requests to it.

## Install with the installer

From a trusted Debian/Ubuntu server:

```sh
sudo bash install.sh --add-ui
```

This installs the backend as usual, downloads the UI archive matching the same
release tag, installs the static files in `/var/www/hex/`, installs Nginx if
needed, and creates `/etc/nginx/sites-available/hex` plus its enabled symlink.

The installer does not overwrite an existing HEX Nginx site or enabled-site
entry. If either already exists, it leaves it untouched. Review the generated
configuration and run `sudo nginx -t` before reloading after manual edits.

Use the same standalone release installer for both fresh installations and
upgrades. It updates the static UI automatically when the UI is already
installed; pass `--no-ui` to skip that step. Once the latest installer has
installed the update agent, a user can also check for releases and request an
update from **Settings → Updates**. That flow uses a fixed systemd helper and
the same checksum-verifying installer; it does not expose arbitrary commands.

The generated site uses `server_name hex.local`. Change that to a hostname
resolved by your LAN DNS (or another name you use) and point it at the HEX
server. The installer does not change firewall rules or configure DNS.

## Manual installation

Download the UI archive for the same release as the backend from the
[GitHub releases](https://github.com/shejby/hex/releases) page. Verify it using
the release's `checksums.txt`, then extract its contents into
`/var/www/hex/`. The archive contains only:

```text
index.html
assets/app.css
assets/app.js
```

Create a site such as `/etc/nginx/sites-available/hex`:

```nginx
server {
    listen 80;
    server_name hex.local;

    # HEX logs safe route metadata itself; avoid request URLs and client IPs here.
    access_log off;

    root /var/www/hex;
    index index.html;

    client_max_body_size 512m;
    client_body_timeout 10m;

    location /api/ {
        proxy_request_buffering off;
        proxy_read_timeout 1h;
        proxy_send_timeout 1h;
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location = /healthz {
        proxy_pass http://127.0.0.1:8080/healthz;
    }

    location = /metrics {
        proxy_pass http://127.0.0.1:8080/metrics;
    }

    location / {
        try_files $uri $uri/ =404;
    }
}
```

Enable and validate it:

```sh
sudo ln -s /etc/nginx/sites-available/hex /etc/nginx/sites-enabled/hex
sudo nginx -t
sudo systemctl enable --now nginx
sudo systemctl reload nginx
```

If the enabled-site link already exists, inspect it rather than replacing it.

## Network and security

- Keep HEX bound to `127.0.0.1:8080`; Nginx is the LAN entry point.
- HEX APIs have no general built-in authentication. The same-origin check
  on the in-app update request is a CSRF mitigation, not user authentication.
  Only make this site reachable from a trusted LAN and restrict port 80 at your
  network firewall as appropriate.
- This example does not configure TLS, authentication, public access, or
  firewall rules. Add those at your own access layer before exposing HEX
  outside the trusted LAN.
- The UI sends the selected JSON file directly to `POST /api/imports`; the
  browser does not store a copy in the application. The API accepts up to 512 MiB
  and streams the original document to disk while indexing workouts incrementally.
  Keep enough free disk space for the source archive and SQLite database.
