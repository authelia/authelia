// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { parse } from "yaml";
import { assemble, combinations, normalizePicks } from "../../assets/js/get-started/assemble.js";

const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));
data.clients = JSON.parse(readFileSync(new URL("../../data/getstarted_clients.json", import.meta.url), "utf8"));

// The tests below see every bare-metal choice as available, as they will be once each install method is built.
const open = structuredClone(data);
for (const axis of open.axes.filter((a) => a.name === "deployment" || a.name === "install")) for (const c of axis.choices) c.available = true;
const bare = combinations(open).filter((p) => p.deployment === "bare-metal");

test("the install methods are debian, arch, nixos and freebsd", () => {
  assert.deepEqual(
    data.axes.find((a) => a.name === "install").choices.map((c) => [c.value, c.label]),
    [
      ["debian", "Debian / Ubuntu"],
      ["arch", "Arch Linux"],
      ["nixos", "NixOS"],
      ["freebsd", "FreeBSD"],
    ],
  );
});

test("bare-metal offers nginx and caddy, no openid connect, and one ldap option per install method", () => {
  assert.deepEqual([...new Set(bare.map((p) => p.install))], ["debian", "arch", "nixos", "freebsd"]);
  for (const p of bare) {
    assert.ok(["nginx", "caddy"].includes(p.proxy), JSON.stringify(p));
    assert.equal(p.oidc, undefined, JSON.stringify(p));
    if (p.install === "debian") assert.ok(["file", "openldap"].includes(p.users), JSON.stringify(p));
    else assert.ok(["file", "lldap"].includes(p.users), JSON.stringify(p));
    if (p.users === "openldap") assert.equal(p.ldapui, "lam", JSON.stringify(p));
    else assert.equal(p.ldapui, undefined, JSON.stringify(p));
  }
  for (const users of ["file", "lldap", "openldap"]) assert.ok(combinations(open).some((p) => p.deployment === "docker" && p.users === users));
});

test("switching to bare-metal falls back to choices bare-metal allows", () => {
  const picks = normalizePicks(open, { deployment: "bare-metal", install: "debian", proxy: "traefik", users: "lldap", oidc: "on" });
  assert.equal(picks.proxy, "caddy");
  assert.equal(picks.users, "file");
  assert.equal(picks.oidc, undefined);
  assert.equal(normalizePicks(open, { deployment: "bare-metal", install: "arch", users: "openldap" }).users, "file");
  assert.equal(normalizePicks(open, { deployment: "bare-metal", install: "nixos", users: "lldap" }).users, "lldap");
});

test("docker's files aren't written for bare-metal", () => {
  for (const p of bare) {
    for (const name of ["compose", "traefik", "envoy", "renew", "lldap-user", "lldap-authelia"]) {
      assert.equal(assemble(open, name, p, {}), null, `${name} for ${JSON.stringify(p)}`);
    }
  }
});

test("a choice that needs docker or one install method says so", () => {
  const choice = (axis, value) => data.axes.find((a) => a.name === axis).choices.find((c) => c.value === value);
  assert.deepEqual(choice("users", "lldap").requires, [{ deployment: ["docker"] }, { install: ["arch", "nixos", "freebsd"] }]);
  assert.deepEqual(choice("users", "openldap").requires, [{ deployment: ["docker"] }, { install: ["debian"] }]);
  assert.deepEqual(choice("proxy", "traefik").requires, { deployment: ["docker"] });
});

const debian = (extra = {}) => ({ deployment: "bare-metal", install: "debian", proxy: "nginx", certificates: "local", storage: "sqlite", users: "file", sessions: "internal", ...extra });
const file = (name, picks) => assemble(open, name, picks, { username: "john" });

test("bare-metal and debian can be picked", () => {
  const avail = (axis, value) => data.axes.find((a) => a.name === axis).choices.find((c) => c.value === value).available;
  assert.equal(avail("deployment", "bare-metal"), true);
  assert.equal(avail("install", "debian"), true);
});

test("debian adds authelia's apt repository as the bare-metal page documents it", () => {
  const s = file("setup", debian());
  assert.match(s, /\[ "\$\(id -u\)" -eq 0 \] \|\| \{ echo 'Run this with sudo: sudo bash setup\.sh' >&2; exit 1; \}/);
  assert.ok(s.includes("curl -fsSL https://www.authelia.com/keys/authelia-security.gpg -o /usr/share/keyrings/authelia-security.gpg"));
  assert.ok(s.includes(`echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/authelia-security.gpg] https://apt.authelia.com stable main" \\\n  > /etc/apt/sources.list.d/authelia.list`));
  assert.match(s, /apt-get install -y authelia nginx\n/);
  assert.ok(!s.includes("cloudsmith"));
});

test("debian takes nginx from nginx.org's mainline repository, as the guide needs nginx 1.29.8", () => {
  const s = file("setup", debian());
  assert.ok(s.includes("curl -fsSL https://nginx.org/keys/nginx_signing.key | gpg --dearmor --yes -o /usr/share/keyrings/nginx-archive-keyring.gpg\n"));
  assert.ok(s.includes(`echo "deb [signed-by=/usr/share/keyrings/nginx-archive-keyring.gpg] https://nginx.org/packages/mainline/$(sed -n 's/^ID=//p' /etc/os-release) $(sed -n 's/^VERSION_CODENAME=//p' /etc/os-release) nginx" \\\n  > /etc/apt/sources.list.d/nginx.list\n`));
  assert.ok(s.includes("printf 'Package: *\\nPin: origin nginx.org\\nPin: release o=nginx\\nPin-Priority: 900\\n' > /etc/apt/preferences.d/99nginx\n"));
  assert.ok(!file("setup", debian({ proxy: "caddy" })).includes("nginx.org"));
});

test("debian adds caddy's apt repository for caddy", () => {
  const s = file("setup", debian({ proxy: "caddy" }));
  assert.ok(s.includes("curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor --yes -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg"));
  assert.ok(s.includes("curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' > /etc/apt/sources.list.d/caddy-stable.list"));
  assert.match(s, /apt-get install -y authelia caddy\n/);
});

test("bare-metal files never reach for docker", () => {
  for (const p of bare)
    for (const f of open.files) {
      const text = file(f.name, p);
      if (text !== null) assert.ok(!/docker|[\s'"=]\/(?:config|secrets)\//.test(text), `${f.name} for ${JSON.stringify(p)}`);
    }
});

test("debian keeps secrets in authelia's state directory and creates each once", () => {
  const s = file("setup", debian());
  assert.ok(s.includes("install -d -m 0750 -o authelia -g authelia /var/lib/authelia\ninstall -d -m 0700 -o authelia -g authelia /var/lib/authelia/secrets\n"));
  assert.ok(s.includes('[ -f "/var/lib/authelia/secrets/$1" ] || authelia crypto rand --length 64 --charset alphanumeric --file "/var/lib/authelia/secrets/$1"'));
  assert.ok(s.includes("secret SESSION_SECRET\nsecret STORAGE_ENCRYPTION_KEY\nsecret RESET_PASSWORD_JWT_SECRET\n"));
  assert.ok(s.includes("chown -R authelia:authelia /var/lib/authelia\n"));
  assert.ok(s.includes("if [ ! -f /etc/authelia/users_database.yaml ]; then"));
  assert.ok(s.includes("cat > /etc/authelia/users_database.yaml <<EOF"));
});

test("debian's configuration uses the package's paths and listens only locally", () => {
  const c = parse(file("configuration", debian()));
  assert.equal(c.server.address, "tcp://127.0.0.1:9091");
  assert.equal(c.notifier.filesystem.filename, "/var/lib/authelia/notification.txt");
  assert.equal(c.authentication_backend.file.path, "/etc/authelia/users_database.yaml");
  assert.equal(c.storage.local.path, "/var/lib/authelia/db.sqlite3");
  assert.equal(parse(file("configuration", debian({ storage: "postgres", sessions: "redis" }))).storage.postgres.address, "tcp://127.0.0.1:5432");
  assert.equal(parse(file("configuration", debian({ storage: "mysql", sessions: "redis" }))).cache.redis.address, "tcp://127.0.0.1:6379");
});

test("debian passes authelia its secrets through a systemd drop-in", () => {
  const d = file("systemd", debian());
  assert.equal(d, "[Service]\nEnvironment=AUTHELIA_SESSION_SECRET_FILE=/var/lib/authelia/secrets/SESSION_SECRET\nEnvironment=AUTHELIA_STORAGE_ENCRYPTION_KEY_FILE=/var/lib/authelia/secrets/STORAGE_ENCRYPTION_KEY\nEnvironment=AUTHELIA_IDENTITY_VALIDATION_RESET_PASSWORD_JWT_SECRET_FILE=/var/lib/authelia/secrets/RESET_PASSWORD_JWT_SECRET\n");
  assert.equal(open.files.find((f) => f.name === "systemd").path, "authelia/get-started.conf");
  const s = file("start", debian());
  assert.ok(s.includes("install -D -m 0644 authelia/get-started.conf /etc/systemd/system/authelia.service.d/get-started.conf\n"));
  assert.ok(s.includes("install -m 0440 -o authelia -g authelia authelia/configuration.yaml /etc/authelia/configuration.yml\n"));
  assert.ok(s.includes("systemctl daemon-reload\n"));
  assert.equal(file("systemd", { ...debian(), deployment: "docker", install: undefined }), null);
});

test("debian's self-signed certificate lives where the proxy can read it", () => {
  const s = file("setup", debian());
  assert.ok(s.includes("mkdir -p /etc/ssl/authelia\n[ -f /etc/ssl/authelia/public.crt ] || authelia crypto certificate rsa generate --directory /etc/ssl/authelia"));
  assert.ok(file("setup", debian({ proxy: "caddy" })).includes("chgrp caddy /etc/ssl/authelia/private.pem\nchmod 0640 /etc/ssl/authelia/private.pem\n"));
  assert.ok(file("nginx-ssl", debian()).includes("ssl_certificate /etc/ssl/authelia/public.crt;\nssl_certificate_key /etc/ssl/authelia/private.pem;\n"));
});

test("debian's nginx site proxies to authelia on localhost and serves the example page itself", () => {
  const n = file("nginx-site", debian());
  assert.ok(!n.includes("resolver"));
  assert.match(n, /server_name auth\.example\.com;[\s\S]*?set \$upstream http:\/\/127\.0\.0\.1:9091;/);
  assert.match(n, /server_name secure\.example\.com;[\s\S]*?root \/var\/www\/secure;[\s\S]*?include \/etc\/nginx\/snippets\/authelia-authrequest\.conf;/);
  assert.ok(n.includes("include /etc/nginx/snippets/ssl.conf;"));
  assert.ok(file("nginx-authelia-location", debian()).startsWith("set $upstream_authelia http://127.0.0.1:9091/api/authz/auth-request;\n"));
  assert.equal(file("nginx-site", debian({ proxy: "caddy" })), null);
  const s = file("start", debian());
  assert.ok(s.includes("install -d /etc/nginx/snippets\ninstall -m 0644 nginx/snippets/*.conf /etc/nginx/snippets/\ninstall -m 0644 nginx/conf.d/default.conf /etc/nginx/conf.d/default.conf\n"));
  assert.ok(file("setup", debian()).includes("install -d /var/www/secure\n"));
});

test("debian's caddyfile proxies to authelia on localhost and serves the example page itself", () => {
  const c = file("caddy", debian({ proxy: "caddy" }));
  assert.ok(c.includes("\treverse_proxy 127.0.0.1:9091\n"));
  assert.ok(c.includes("\tforward_auth 127.0.0.1:9091 {\n"));
  assert.ok(c.includes("\troot * /var/www/secure\n\tfile_server\n"));
  assert.ok(c.includes("\ttls /etc/ssl/authelia/public.crt /etc/ssl/authelia/private.pem\n"));
  assert.ok(file("start", debian({ proxy: "caddy" })).includes("install -m 0644 caddy/Caddyfile /etc/caddy/Caddyfile\n"));
});

test("debian's start script copies the files into place, then enables and restarts the services", () => {
  const s = file("start", debian());
  assert.match(s, /\[ "\$\(id -u\)" -eq 0 \] \|\| \{ echo 'Run this with sudo: sudo bash start\.sh' >&2; exit 1; \}/);
  assert.ok(s.indexOf("install -m 0440") < s.indexOf("systemctl restart"));
  assert.ok(s.includes("systemctl enable authelia nginx\nsystemctl restart authelia nginx\n"));
  assert.ok(s.includes('grep -qF "${HOSTS}" /etc/hosts || echo "${HOSTS}" >> /etc/hosts\n'));
  assert.ok(file("start", debian({ proxy: "caddy" })).includes("systemctl enable authelia caddy\nsystemctl restart authelia caddy\n"));
});

test("debian installs the database, redis and openldap packages it needs", () => {
  assert.match(file("setup", debian({ storage: "postgres", sessions: "redis" })), /apt-get install -y authelia nginx postgresql redis-server\n/);
  assert.match(file("setup", debian({ storage: "mysql", proxy: "caddy", users: "openldap", ldapui: "lam" })), /apt-get install -y authelia caddy mariadb-server php-fpm ldap-account-manager jq\n/);
});

test("debian creates the postgresql role and database once and sets the password every run", () => {
  const s = file("setup", debian({ storage: "postgres" }));
  assert.ok(s.includes(`runuser -u postgres -- psql -q -v ON_ERROR_STOP=1 -v password="$(cat /var/lib/authelia/secrets/POSTGRES_PASSWORD)" <<'EOF'\nSELECT 'CREATE ROLE authelia LOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'authelia')\\gexec\nALTER ROLE authelia PASSWORD :'password';\nSELECT 'CREATE DATABASE authelia OWNER authelia' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'authelia')\\gexec\nEOF\n`));
  assert.ok(s.indexOf("secret POSTGRES_PASSWORD") < s.indexOf("runuser -u postgres"));
  assert.ok(file("systemd", debian({ storage: "postgres" })).includes("Environment=AUTHELIA_STORAGE_POSTGRES_PASSWORD_FILE=/var/lib/authelia/secrets/POSTGRES_PASSWORD\n"));
});

test("debian creates the mariadb user for authelia's tcp connection", () => {
  const s = file("setup", debian({ storage: "mysql" }));
  assert.ok(s.includes("mariadb <<EOF\nCREATE DATABASE IF NOT EXISTS authelia;\nCREATE USER IF NOT EXISTS 'authelia'@'127.0.0.1';\nALTER USER 'authelia'@'127.0.0.1' IDENTIFIED BY '$(cat /var/lib/authelia/secrets/MYSQL_PASSWORD)';\nGRANT ALL PRIVILEGES ON authelia.* TO 'authelia'@'127.0.0.1';\nEOF\n"));
});

test("debian gives redis a password through an included file", () => {
  const s = file("setup", debian({ sessions: "redis" }));
  assert.ok(s.includes(`(umask 027 && printf 'requirepass %s\\n' "$(cat /var/lib/authelia/secrets/REDIS_PASSWORD)" > /etc/redis/authelia.conf)\nchgrp redis /etc/redis/authelia.conf\ngrep -qxF 'include /etc/redis/authelia.conf' /etc/redis/redis.conf || echo 'include /etc/redis/authelia.conf' >> /etc/redis/redis.conf\nsystemctl restart redis-server\n`));
});

test("debian preseeds slapd, lets authelia reset passwords and adds the directory once", () => {
  const s = file("setup", debian({ users: "openldap", ldapui: "lam" }));
  assert.ok(s.includes("secret OPENLDAP_ADMIN_PASSWORD\nsecret LDAP_AUTHELIA_PASSWORD\n"));
  assert.ok(s.includes("debconf-set-selections <<EOF\nslapd slapd/domain string example.com\nslapd shared/organization string example.com\nslapd slapd/password1 password $(cat /var/lib/authelia/secrets/OPENLDAP_ADMIN_PASSWORD)\nslapd slapd/password2 password $(cat /var/lib/authelia/secrets/OPENLDAP_ADMIN_PASSWORD)\nEOF\napt-get install -y slapd ldap-utils\n"));
  assert.ok(s.includes('olcAccess: {0}to attrs=userPassword by dn.exact="cn=authelia,dc=example,dc=com" write by self write by anonymous auth by * none\n'));
  assert.ok(s.includes("if ! ldapsearch -Q -LLL -Y EXTERNAL -H ldapi:/// -b 'cn=admins,ou=groups,dc=example,dc=com' -s base dn > /dev/null 2>&1; then\n"));
  assert.ok(s.includes("ldapadd -x -H ldapi:/// -D 'cn=admin,dc=example,dc=com' -y /var/lib/authelia/secrets/OPENLDAP_ADMIN_PASSWORD > /dev/null <<EOF\n"));
  for (const dn of ["ou=users,dc=example,dc=com", "ou=groups,dc=example,dc=com", "cn=authelia,dc=example,dc=com", "uid=john,ou=users,dc=example,dc=com", "cn=admins,ou=groups,dc=example,dc=com"]) assert.ok(s.includes(`dn: ${dn}\n`), dn);
  assert.ok(s.includes("member: uid=john,ou=users,dc=example,dc=com\n"));
  assert.ok(s.indexOf("debconf-set-selections") > s.indexOf("apt-get install -y authelia"));
  const c = parse(file("configuration", debian({ users: "openldap", ldapui: "lam" }))).authentication_backend.ldap;
  assert.deepEqual(c, { implementation: "rfc2307bis", address: "ldap://127.0.0.1", base_dn: "dc=example,dc=com", additional_users_dn: "ou=users", additional_groups_dn: "ou=groups", user: "cn=authelia,dc=example,dc=com" });
});

test("debian points lam at the directory and replaces its default password once", () => {
  const s = file("setup", debian({ users: "openldap", ldapui: "lam" }));
  assert.ok(s.includes("secret LAM_PASSWORD\n"));
  assert.ok(s.includes("sed -i 's|^listen = .*|listen = /run/php/php-fpm.sock|' /etc/php/*/fpm/pool.d/www.conf\nsystemctl restart 'php*-fpm.service'\nusermod -aG www-data nginx\n"));
  assert.ok(file("setup", debian({ proxy: "caddy", users: "openldap", ldapui: "lam" })).includes("usermod -aG www-data caddy\n"));
  assert.ok(s.includes(`if jq -e '.Admins == "cn=Manager,dc=my-domain,dc=com"' /var/lib/ldap-account-manager/config/lam.conf > /dev/null; then\n`));
  assert.ok(s.includes(`hash="{CRYPT-SHA512}$(openssl passwd -6 -salt "\${salt}" -stdin < /var/lib/authelia/secrets/LAM_PASSWORD) $(printf '%s' "\${salt}" | base64)"`));
  for (const want of ['.ServerURL = "ldapi:///"', '.Admins = "cn=admin,\\($dn)"', ".Passwd = $pw", '.typeSettings.suffix_user = "ou=users,\\($dn)"', '.typeSettings.modules_group = "groupOfNames"', ".toolSettings.treeViewSuffix = $dn", ".password = $pw"]) assert.ok(s.includes(want), want);
});

test("debian's proxies serve lam behind authelia and keep its private folders private", () => {
  const n = file("nginx-site", debian({ users: "openldap", ldapui: "lam" }));
  assert.match(n, /server_name ldap\.example\.com;[\s\S]*?root \/usr\/share\/ldap-account-manager;[\s\S]*?fastcgi_pass unix:\/run\/php\/php-fpm\.sock;/);
  assert.match(n, /location ~ \^\/\(tmp\/internal\|sess\|config\|docs\/devel\|docs\/schema\|lib\|help\|locale\)\/\|\^\/tmp\/\.\*\\\.\(php\|inc\)\$ \{\n\s+return 403;/);
  const c = file("caddy", debian({ proxy: "caddy", users: "openldap", ldapui: "lam" }));
  assert.match(c, /ldap\.example\.com \{[\s\S]*?forward_auth 127\.0\.0\.1:9091[\s\S]*?respond @private 403\n\troot \* \/usr\/share\/ldap-account-manager\n\tphp_fastcgi unix\/\/run\/php\/php-fpm\.sock\n\tfile_server\n\}/);
});

test("debian installs certbot for nginx with let's encrypt", () => {
  assert.match(file("setup", debian({ certificates: "letsencrypt" })), /apt-get install -y authelia nginx certbot\n/);
  assert.match(file("setup", debian({ certificates: "letsencrypt", proxy: "caddy" })), /apt-get install -y authelia caddy\n/);
  assert.ok(!file("setup", debian({ certificates: "letsencrypt" })).includes("/etc/ssl/authelia"));
});

test("debian's nginx gets its first certificate through the webroot it renews with", () => {
  const s = file("start", debian({ certificates: "letsencrypt", users: "openldap", ldapui: "lam" }));
  const first = s.indexOf("if [ ! -f /etc/letsencrypt/live/example.com/fullchain.pem ]; then\n");
  assert.ok(first > 0);
  assert.ok(s.includes("  install -d /var/www/letsencrypt\n  printf 'server {\\n    listen 80 default_server;\\n    root /var/www/letsencrypt;\\n}\\n' > /etc/nginx/conf.d/default.conf\n  systemctl restart nginx\n"));
  assert.ok(s.includes("  certbot certonly --webroot -w /var/www/letsencrypt \\\n    --non-interactive --agree-tos --register-unsafely-without-email \\\n    --server https://acme-v02.api.letsencrypt.org/directory \\\n    -d 'auth.example.com' -d 'secure.example.com' \\\n    -d 'ldap.example.com' \\\n    --cert-name 'example.com' --deploy-hook 'systemctl reload nginx'\nfi\n"));
  assert.ok(first < s.indexOf("install -m 0644 nginx/conf.d/default.conf"));
  assert.ok(!s.includes("/etc/hosts"));
  assert.ok(!file("start", debian({ certificates: "letsencrypt", proxy: "caddy" })).includes("certbot"));
});

test("debian's nginx answers the challenge from the webroot on port 80 for renewals", () => {
  const n = file("nginx-site", debian({ certificates: "letsencrypt" }));
  assert.ok(n.includes("    location /.well-known/acme-challenge/ {\n        root /var/www/letsencrypt;\n    }\n"));
  assert.ok(!n.includes("certbot:8080"));
  assert.ok(file("nginx-ssl", debian({ certificates: "letsencrypt" })).includes("ssl_certificate /etc/letsencrypt/live/example.com/fullchain.pem;\n"));
});

test("debian's caddy asks let's encrypt's production directory itself", () => {
  const c = file("caddy", debian({ certificates: "letsencrypt", proxy: "caddy" }));
  assert.ok(c.startsWith("{\n\tacme_ca https://acme-v02.api.letsencrypt.org/directory\n}\n"));
  assert.ok(!c.includes("\ttls "));
});

const arch = (extra = {}) => debian({ install: "arch", ...extra });

test("arch installs from the official repositories after a full upgrade and builds authelia from the aur", () => {
  const s = file("setup", arch({ storage: "postgres", sessions: "redis", certificates: "letsencrypt" }));
  assert.match(s, /pacman -Syu --noconfirm --needed base-devel git curl jq nginx-mainline postgresql valkey certbot\n/);
  assert.match(file("setup", arch({ proxy: "caddy", storage: "mysql" })), /pacman -Syu --noconfirm --needed base-devel git curl jq caddy mariadb\n/);
  assert.ok(s.includes(`  [ -n "\${SUDO_USER:-}" ] && [ "\${SUDO_USER}" != root ] || { echo 'Run this with sudo from your own account: makepkg refuses to build as root.' >&2; exit 1; }\n`));
  assert.ok(s.includes(`  if ! pacman -Q "$1" > /dev/null 2>&1; then\n`));
  assert.ok(s.includes(`    runuser -u "\${SUDO_USER}" -- git clone "https://aur.archlinux.org/$1.git" "\${dir}"\n`));
  assert.ok(s.includes(`    (cd "\${dir}" && runuser -u "\${SUDO_USER}" -- makepkg --noconfirm)\n    pacman -U --noconfirm "\${dir}"/*.pkg.tar.zst\n`));
  assert.ok(s.includes("aur authelia-bin\n"));
  assert.ok(!s.includes("aur lldap-bin"));
  assert.ok(!/apt-get|apt\.authelia/.test(s));
});

test("arch shares debian's authelia layout, secrets and drop-in", () => {
  const s = file("setup", arch());
  assert.ok(s.includes("install -d -m 0700 -o authelia -g authelia /var/lib/authelia/secrets\n"));
  assert.ok(s.includes("cat > /etc/authelia/users_database.yaml <<EOF"));
  assert.equal(file("systemd", arch()), file("systemd", debian()));
  assert.equal(file("configuration", arch()), file("configuration", debian()));
  const st = file("start", arch());
  assert.ok(st.includes("install -D -m 0644 authelia/get-started.conf /etc/systemd/system/authelia.service.d/get-started.conf\n"));
});

test("arch's nginx gets a main configuration that loads the site and snippets the guide writes", () => {
  const s = file("setup", arch());
  assert.ok(s.includes("install -d /etc/nginx/conf.d /etc/nginx/snippets\ncat > /etc/nginx/nginx.conf <<'EOF'\nuser http;\nworker_processes auto;\n\nevents {\n    worker_connections 1024;\n}\n\nhttp {\n    include mime.types;\n    default_type application/octet-stream;\n    sendfile on;\n    include /etc/nginx/conf.d/*.conf;\n}\nEOF\n"));
  assert.ok(file("start", arch()).includes("install -m 0644 nginx/conf.d/default.conf /etc/nginx/conf.d/default.conf\n"));
});

test("arch initializes postgresql and mariadb once, then creates authelia's database like debian", () => {
  const p = file("setup", arch({ storage: "postgres" }));
  assert.ok(p.includes("[ -f /var/lib/postgres/data/PG_VERSION ] || runuser -u postgres -- initdb -D /var/lib/postgres/data --auth-local=peer --auth-host=scram-sha-256\nsystemctl enable --now postgresql\n"));
  assert.ok(p.indexOf("systemctl enable --now postgresql") < p.indexOf("runuser -u postgres -- psql"));
  const m = file("setup", arch({ storage: "mysql" }));
  assert.ok(m.includes("[ -d /var/lib/mysql/mysql ] || mariadb-install-db --user=mysql --basedir=/usr --datadir=/var/lib/mysql\nsystemctl enable --now mariadb\n"));
  assert.ok(m.indexOf("systemctl enable --now mariadb") < m.indexOf("mariadb <<EOF"));
});

test("arch gives valkey its password through an included file", () => {
  const s = file("setup", arch({ sessions: "redis" }));
  assert.ok(s.includes(`(umask 027 && printf 'requirepass %s\\n' "$(cat /var/lib/authelia/secrets/REDIS_PASSWORD)" > /etc/valkey/authelia.conf)\nchgrp valkey /etc/valkey/authelia.conf\ngrep -qxF 'include /etc/valkey/authelia.conf' /etc/valkey/valkey.conf || echo 'include /etc/valkey/authelia.conf' >> /etc/valkey/valkey.conf\nsystemctl enable valkey\nsystemctl restart valkey\n`));
});

test("arch schedules certbot's renewals itself, as its package has no timer", () => {
  const s = file("setup", arch({ certificates: "letsencrypt" }));
  assert.ok(s.includes("cat > /etc/systemd/system/certbot-renew.service <<'EOF'\n[Unit]\nDescription=Renew Let's Encrypt certificates\n\n[Service]\nType=oneshot\nExecStart=/usr/bin/certbot renew --quiet\nEOF\n"));
  assert.ok(s.includes("cat > /etc/systemd/system/certbot-renew.timer <<'EOF'\n[Unit]\nDescription=Renew Let's Encrypt certificates twice a day\n\n[Timer]\nOnCalendar=*-*-* 00,12:00:00\nRandomizedDelaySec=1h\nPersistent=true\n\n[Install]\nWantedBy=timers.target\nEOF\nsystemctl daemon-reload\nsystemctl enable --now certbot-renew.timer\n"));
  assert.ok(file("start", arch({ certificates: "letsencrypt" })).includes("certbot certonly --webroot -w /var/www/letsencrypt"));
});

test("arch's lldap comes from the aur with its configuration and secrets from the guide", () => {
  const s = file("setup", arch({ users: "lldap" }));
  assert.ok(s.includes("aur authelia-bin\naur lldap-bin\n"));
  assert.ok(s.includes("secret LLDAP_JWT_SECRET --mode-files 0644\nsecret LLDAP_KEY_SEED --mode-files 0644\nsecret LLDAP_ADMIN_PASSWORD --mode-files 0644\nsecret LDAP_AUTHELIA_PASSWORD\nif [ ! -f /var/lib/authelia/secrets/USER_PASSWORD ]; then\n"));
  const t = file("lldap-config", arch({ users: "lldap" }));
  assert.equal(open.files.find((f) => f.name === "lldap-config").path, "lldap/lldap_config.toml");
  assert.equal(t, 'ldap_host = "127.0.0.1"\nldap_port = 3890\nhttp_host = "127.0.0.1"\nhttp_port = 17170\nhttp_url = "https://lldap.example.com"\nldap_base_dn = "dc=example,dc=com"\nldap_user_dn = "admin"\ndatabase_url = "sqlite:///var/lib/lldap/data/users.db?mode=rwc"\n');
  assert.equal(file("lldap-systemd", arch({ users: "lldap" })), "[Service]\nLoadCredential=jwt_secret:/var/lib/authelia/secrets/LLDAP_JWT_SECRET\nLoadCredential=key_seed:/var/lib/authelia/secrets/LLDAP_KEY_SEED\nLoadCredential=admin_password:/var/lib/authelia/secrets/LLDAP_ADMIN_PASSWORD\nEnvironment=LLDAP_JWT_SECRET_FILE=%d/jwt_secret\nEnvironment=LLDAP_KEY_SEED_FILE=%d/key_seed\nEnvironment=LLDAP_LDAP_USER_PASS_FILE=%d/admin_password\n");
  assert.equal(file("lldap-config", debian()), null);
  const c = parse(file("configuration", arch({ users: "lldap" }))).authentication_backend.ldap;
  assert.deepEqual([new URL(c.address).protocol, new URL(c.address).host], ["ldap:", "127.0.0.1:3890"]);
});

test("arch's start script installs lldap, then adds the reader and authelia through its api once", () => {
  const st = file("start", arch({ users: "lldap" }));
  assert.ok(st.includes("install -m 0640 -g lldap lldap/lldap_config.toml /etc/lldap.toml\ninstall -D -m 0644 lldap/get-started.conf /etc/systemd/system/lldap.service.d/get-started.conf\n"));
  assert.ok(st.includes("systemctl enable lldap\nsystemctl restart lldap\nsh lldap/bootstrap.sh\n"));
  assert.ok(st.indexOf("sh lldap/bootstrap.sh") < st.indexOf("systemctl restart authelia"));
  assert.equal(open.files.find((f) => f.name === "lldap-bootstrap").path, "lldap/bootstrap.sh");
  const s = file("lldap-bootstrap", arch({ users: "lldap" }));
  assert.ok(s.startsWith("#!/bin/sh\nset -eu\n"));
  assert.ok(!/<<<|^\s*local\s|pipefail/m.test(s));
  assert.ok(s.includes(`[ -n "\${TOKEN}" ] && [ "\${TOKEN}" != null ] || { echo 'Could not log in to LLDAP.' >&2; exit 1; }\n`));
  assert.ok(s.includes("--retry 30 --retry-connrefused --retry-delay 1"));
  assert.ok(s.includes(`lldap_user lldap_admin /var/lib/authelia/secrets/USER_PASSWORD <<EOF\n{"id": "john", "email": "john@example.com", "displayName": "John Doe"}\nEOF\n`));
  assert.ok(s.includes(`lldap_user lldap_password_manager /var/lib/authelia/secrets/LDAP_AUTHELIA_PASSWORD <<EOF\n{"id": "authelia", "email": "authelia@example.com", "displayName": "Authelia"}\nEOF\n`));
  assert.ok(s.includes(`LLDAP_USER_PASSWORD="$(cat "$2")" lldap_set_password --base-url http://127.0.0.1:17170 --token "\${TOKEN}" --username "\${id}"`));
  assert.ok(s.includes("mutation($u: CreateUserInput!) { createUser(user: $u) { id } }"));
  assert.ok(s.includes("mutation($id: String!, $g: Int!) { addUserToGroup(userId: $id, groupId: $g) { ok } }"));
});

test("arch's proxies reach lldap on localhost", () => {
  assert.ok(file("nginx-site", arch({ users: "lldap" })).includes("set $upstream http://127.0.0.1:17170;"));
  assert.ok(file("caddy", arch({ users: "lldap", proxy: "caddy" })).includes("\treverse_proxy 127.0.0.1:17170\n"));
});

const nixos = (extra = {}) => debian({ install: "nixos", ...extra });

test("nix strings escape quotes, backslashes and interpolation", () => {
  const m = assemble(open, "nixos", nixos({ certificates: "letsencrypt" }), { email: 'a"b\\c${d}@example.com' });
  assert.ok(m.includes('email = "a\\"b\\\\c\\${d}@example.com";'));
});

test("nixos fetches authelia from nixpkgs for setup and keeps the secrets root-only", () => {
  const s = file("setup", nixos());
  assert.ok(s.includes(`AUTHELIA="$(nix-build '<nixpkgs>' -A authelia --no-out-link)/bin/authelia"\nauthelia() {\n  "\${AUTHELIA}" "$@"\n}\n`));
  assert.ok(s.includes("install -d -m 0700 /etc/authelia/secrets /var/lib/authelia-main\n"));
  assert.ok(s.includes('[ -f "/etc/authelia/secrets/$1" ] || authelia crypto rand'));
  assert.ok(s.includes("cat > /var/lib/authelia-main/users_database.yaml <<EOF"));
  assert.ok(!/apt-get|pacman|chown|systemctl/.test(s));
  const c = parse(file("configuration", nixos()));
  assert.equal(c.storage.local.path, "/var/lib/authelia-main/db.sqlite3");
  assert.equal(c.authentication_backend.file.path, "/var/lib/authelia-main/users_database.yaml");
});

test("nixos's module runs authelia with the guide's configuration and its secrets as credentials", () => {
  const m = file("nixos", nixos({ sessions: "redis", storage: "mysql" }));
  assert.equal(open.files.find((f) => f.name === "nixos").path, "authelia.nix");
  assert.ok(m.startsWith('{ config, pkgs, ... }:\n\nlet\n  credentials = "/run/credentials/authelia-main.service";\nin\n{\n'));
  assert.ok(m.includes("  services.authelia.instances.main = {\n    enable = true;\n    settingsFiles = [ ./configuration.yaml ];\n"));
  assert.ok(m.includes('    secrets.sessionSecretFile = "${credentials}/SESSION_SECRET";\n    secrets.storageEncryptionKeyFile = "${credentials}/STORAGE_ENCRYPTION_KEY";\n    secrets.jwtSecretFile = "${credentials}/RESET_PASSWORD_JWT_SECRET";\n'));
  assert.ok(m.includes('    environmentVariables.AUTHELIA_STORAGE_MYSQL_PASSWORD_FILE = "${credentials}/MYSQL_PASSWORD";\n'));
  assert.ok(m.includes('    environmentVariables.AUTHELIA_CACHE_REDIS_PASSWORD_FILE = "${credentials}/REDIS_PASSWORD";\n'));
  assert.ok(m.includes('    "SESSION_SECRET:/etc/authelia/secrets/SESSION_SECRET"\n'));
  assert.ok(m.includes('    "MYSQL_PASSWORD:/etc/authelia/secrets/MYSQL_PASSWORD"\n'));
  assert.ok(m.includes("  networking.firewall.allowedTCPPorts = [ 80 443 ];\n"));
  assert.ok(!/[A-Za-z0-9]{64}/.test(m));
  let depth = 0;
  for (const ch of m.replace(/"(?:[^"\\]|\\.)*"/g, "")) {
    if ("{[(".includes(ch)) depth++;
    if ("}])".includes(ch)) depth--;
    assert.ok(depth >= 0);
  }
  assert.equal(depth, 0);
  assert.ok(m.trimEnd().endsWith("}"));
});

test("nixos uses postgresql's own users over its socket", () => {
  const m = file("nixos", nixos({ storage: "postgres" }));
  assert.ok(m.includes('  services.postgresql = {\n    enable = true;\n    ensureDatabases = [ "authelia-main" ];\n    ensureUsers = [ { name = "authelia-main"; ensureDBOwnership = true; } ];\n  };\n'));
  const c = parse(file("configuration", nixos({ storage: "postgres" }))).storage.postgres;
  assert.deepEqual(c, { address: "unix:///run/postgresql/.s.PGSQL.5432", database: "authelia-main", username: "authelia-main" });
  assert.equal(parse(file("configuration", debian({ storage: "postgres" }))).storage.postgres.username, "authelia");
  assert.ok(file("nixos", nixos({ storage: "postgres" })).includes('  systemd.services.authelia-main.after = [ "postgresql.target" ];\n  systemd.services.authelia-main.requires = [ "postgresql.target" ];\n'));
  assert.ok(!file("nixos", nixos({ storage: "postgres" })).includes("POSTGRES_PASSWORD"));
});

test("nixos creates authelia's mariadb user and redis password before authelia starts", () => {
  const m = file("nixos", nixos({ storage: "mysql", sessions: "redis" }));
  assert.ok(m.includes("  systemd.services.authelia-main-mysql = {\n"));
  assert.ok(m.includes('    before = [ "authelia-main.service" ];\n    requiredBy = [ "authelia-main.service" ];\n'));
  assert.ok(m.includes("      ALTER USER 'authelia'@'127.0.0.1' IDENTIFIED BY '$(cat /etc/authelia/secrets/MYSQL_PASSWORD)';\n"));
  assert.ok(m.includes('  services.redis.servers.authelia = {\n    enable = true;\n    bind = "127.0.0.1";\n    port = 6379;\n    requirePassFile = "/etc/authelia/secrets/REDIS_PASSWORD";\n  };\n'));
});

test("nixos's lldap gets its secrets as credentials and the shared bootstrap runs before authelia", () => {
  const m = file("nixos", nixos({ users: "lldap" }));
  assert.ok(m.includes('      ldap_user_pass_file = "/run/credentials/lldap.service/admin_password";\n'));
  assert.ok(m.includes('    environment.LLDAP_JWT_SECRET_FILE = "/run/credentials/lldap.service/jwt_secret";\n    environment.LLDAP_KEY_SEED_FILE = "/run/credentials/lldap.service/key_seed";\n'));
  assert.ok(!m.includes("jwt_secret_file"));
  assert.ok(m.includes('    "admin_password:/etc/authelia/secrets/LLDAP_ADMIN_PASSWORD"\n'));
  assert.ok(m.includes('    script = "${pkgs.bash}/bin/bash ${./lldap/bootstrap.sh}";\n'));
  assert.ok(m.includes("    path = [ pkgs.curl pkgs.jq pkgs.lldap ];\n"));
  assert.ok(file("lldap-bootstrap", nixos({ users: "lldap" })).includes("jq -n --rawfile p /etc/authelia/secrets/LLDAP_ADMIN_PASSWORD"));
  assert.ok(file("start", nixos({ users: "lldap" })).includes("install -D -m 0644 lldap/bootstrap.sh /etc/nixos/authelia/lldap/bootstrap.sh\n"));
});

test("nixos's proxies read the guide's files, and the certificate as a credential", () => {
  const n = file("nixos", nixos());
  assert.ok(n.includes("    package = pkgs.nginxMainline;\n"));
  assert.ok(n.includes("    appendHttpConfig = builtins.readFile ./nginx/conf.d/default.conf;\n"));
  assert.ok(n.includes('    "nginx/snippets/ssl.conf".source = ./nginx/snippets/ssl.conf;\n'));
  assert.ok(n.includes('  systemd.services.nginx.serviceConfig.LoadCredential = [\n    "public.crt:/etc/ssl/authelia/public.crt"\n    "private.pem:/etc/ssl/authelia/private.pem"\n  ];\n'));
  assert.ok(file("nginx-ssl", nixos()).includes("ssl_certificate /run/credentials/nginx.service/public.crt;\n"));
  assert.ok(n.includes('  networking.hosts."127.0.0.1" = [ "auth.example.com" "secure.example.com" ];\n'));
  const c = file("nixos", nixos({ proxy: "caddy" }));
  assert.ok(c.includes("  services.caddy = {\n    enable = true;\n    configFile = ./caddy/Caddyfile;\n  };\n"));
  assert.ok(file("caddy", nixos({ proxy: "caddy" })).includes("\ttls /run/credentials/caddy.service/public.crt /run/credentials/caddy.service/private.pem\n"));
});

test("nixos gets let's encrypt certificates for nginx from its acme module", () => {
  const m = file("nixos", nixos({ certificates: "letsencrypt", users: "lldap" }));
  assert.ok(m.includes('    certs."example.com" = {\n      domain = "auth.example.com";\n      extraDomainNames = [ "secure.example.com" "lldap.example.com" ];\n      email = "john@example.com";\n      webroot = "/var/www/letsencrypt";\n      group = "nginx";\n      reloadServices = [ "nginx" ];\n    };\n'));
  assert.ok(m.includes('  systemd.services.nginx.wants = [ "acme-example.com.service" ];\n  systemd.services.nginx.after = [ "acme-example.com.service" ];\n'));
  assert.ok(!m.includes("networking.hosts"));
  assert.ok(file("nginx-ssl", nixos({ certificates: "letsencrypt" })).includes("ssl_certificate /var/lib/acme/example.com/fullchain.pem;\nssl_certificate_key /var/lib/acme/example.com/key.pem;\n"));
  assert.ok(!file("setup", nixos({ certificates: "letsencrypt" })).includes("certbot"));
  for (const install of ["debian", "arch", "nixos"]) assert.ok(!file("setup", debian({ install, certificates: "letsencrypt" })).includes("data/letsencrypt"), install);
});

test("nixos's start script copies the module and its files into /etc/nixos and switches", () => {
  const s = file("start", nixos());
  assert.ok(s.includes("install -d /etc/nixos/authelia\ninstall -m 0644 authelia.nix /etc/nixos/authelia/default.nix\ninstall -m 0644 authelia/configuration.yaml /etc/nixos/authelia/configuration.yaml\n"));
  assert.ok(s.includes("install -m 0644 nginx/snippets/*.conf /etc/nixos/authelia/nginx/snippets/\n"));
  assert.ok(s.includes("grep -q '\\./authelia' /etc/nixos/configuration.nix || { echo 'Add ./authelia to the imports in /etc/nixos/configuration.nix, then run this again.' >&2; exit 1; }\nnixos-rebuild switch\n"));
  assert.ok(!/\/etc\/hosts|systemctl|certbot/.test(s));
});

const freebsd = (extra = {}) => debian({ install: "freebsd", ...extra });

test("freebsd's scripts are posix sh run as root, and install authelia and what was picked with pkg", () => {
  for (const name of ["setup", "start"]) assert.ok(file(name, freebsd()).startsWith(`#!/bin/sh\nset -eu\n[ "$(id -u)" -eq 0 ] || { echo 'Run this as root: sh ${name}.sh' >&2; exit 1; }\n`), name);
  assert.ok(file("setup", freebsd()).includes("pkg install -y authelia nginx\n"));
  assert.ok(file("setup", freebsd({ proxy: "caddy", storage: "postgres", sessions: "redis", users: "lldap" })).includes("pkg install -y authelia caddy postgresql18-server redis lldap curl jq\n"));
  assert.ok(file("setup", freebsd({ storage: "mysql", certificates: "letsencrypt" })).includes("pkg install -y authelia nginx mariadb118-server py312-certbot\n"));
  for (const p of bare.filter((p) => p.install === "freebsd"))
    for (const name of ["setup", "start", "lldap-bootstrap"]) {
      const text = file(name, p);
      if (text !== null) assert.ok(!/apt-get|pacman|systemctl|runuser|install -D|<<<|\$\{@:|read -rsp|^\s*local\s|pipefail|\/var\/lib\//m.test(text), `${name} for ${JSON.stringify(p)}`);
    }
});

test("freebsd asks for the password without echoing it, in posix sh", () => {
  const fn = file("setup", freebsd()).match(/^password\(\) \{\n[\s\S]*?\n\}\n/m)[0];
  assert.ok(fn.includes("stty -echo"));
  const run = (input) => spawnSync("sh", ["-eu", "-c", `${fn}P="$(password john)"; printf '%s' "$P"`], { input, encoding: "utf8" });
  assert.notEqual(run("\n").status, 0);
  assert.equal(run("s3cret\n").stdout, "s3cret");
});

test("freebsd enables each service with sysrc and passes authelia its secrets through an env file", () => {
  const s = file("setup", freebsd({ proxy: "caddy", sessions: "redis", users: "lldap" }));
  assert.ok(s.includes("sysrc authelia_enable=YES authelia_env_file=/usr/local/etc/authelia.env\n"));
  assert.ok(s.includes("sysrc caddy_enable=YES\n"));
  assert.ok(s.includes("sysrc redis_enable=YES\n"));
  assert.ok(s.includes("sysrc lldap_enable=YES lldap_env_file=/usr/local/etc/lldap.env\n"));
  assert.equal(open.files.find((f) => f.name === "authelia-env").path, "authelia/authelia.env");
  const env = file("authelia-env", freebsd({ sessions: "redis", users: "lldap" }));
  assert.ok(env.startsWith("AUTHELIA_SESSION_SECRET_FILE=/var/db/authelia/secrets/SESSION_SECRET\n"));
  assert.ok(env.includes("AUTHELIA_CACHE_REDIS_PASSWORD_FILE=/var/db/authelia/secrets/REDIS_PASSWORD\n"));
  assert.ok(env.includes("AUTHELIA_AUTHENTICATION_BACKEND_LDAP_PASSWORD_FILE=/var/db/authelia/secrets/LDAP_AUTHELIA_PASSWORD\n"));
  assert.equal(file("authelia-env", debian()), null);
  assert.equal(file("systemd", freebsd()), null);
});

test("freebsd's configuration and secrets use the port's paths", () => {
  const c = parse(file("configuration", freebsd()));
  assert.equal(c.storage.local.path, "/var/db/authelia/db.sqlite3");
  assert.equal(c.notifier.filesystem.filename, "/var/db/authelia/notification.txt");
  assert.equal(c.authentication_backend.file.path, "/usr/local/etc/authelia/users_database.yaml");
  assert.deepEqual(parse(file("configuration", freebsd({ storage: "postgres" }))).storage.postgres, { address: "tcp://127.0.0.1:5432", database: "authelia", username: "authelia" });
  for (const p of bare) assert.equal(Object.keys(parse(file("configuration", p)).storage ?? {}).length, 1, JSON.stringify(p));
  const st = file("start", freebsd());
  assert.ok(st.includes("install -m 0600 authelia/configuration.yaml /usr/local/etc/authelia.yml\ninstall -m 0644 authelia/authelia.env /usr/local/etc/authelia.env\n"));
  assert.ok(st.endsWith("service authelia restart\nservice nginx restart\n"));
  assert.ok(file("start", freebsd({ proxy: "caddy" })).endsWith("service authelia restart\nservice caddy restart\n"));
  const s = file("setup", freebsd());
  assert.ok(s.includes("install -d -m 0700 /var/db/authelia /var/db/authelia/secrets\ninstall -d /usr/local/etc/authelia\n"));
  assert.ok(s.includes('secret() {\n  name="$1"\n  shift\n  [ -f "/var/db/authelia/secrets/${name}" ] || authelia crypto rand --length 64 --charset alphanumeric --file "/var/db/authelia/secrets/${name}" "$@"\n}\n'));
  assert.ok(s.includes("cat > /usr/local/etc/authelia/users_database.yaml <<EOF"));
  assert.ok(s.includes("[ -f /usr/local/etc/ssl/authelia/public.crt ] || authelia crypto certificate rsa generate --directory /usr/local/etc/ssl/authelia"));
});

test("freebsd initializes postgresql once with password logins, then creates authelia's database as postgres", () => {
  const s = file("setup", freebsd({ storage: "postgres" }));
  assert.ok(s.includes("sysrc postgresql_enable=YES postgresql_initdb_flags='--encoding=utf-8 --lc-collate=C --auth-local=peer --auth-host=scram-sha-256'\n[ -d /var/db/postgres/data18 ] || service postgresql initdb\nservice postgresql restart\n"));
  assert.ok(s.includes(`su postgres -c "psql -q -v ON_ERROR_STOP=1 -v password=$(cat /var/db/authelia/secrets/POSTGRES_PASSWORD)" <<'EOF'\n`));
  assert.ok(s.includes("ALTER ROLE authelia PASSWORD :'password';\n"));
});

test("freebsd starts mariadb and redis through their rc scripts and gives redis a password through an included file", () => {
  const m = file("setup", freebsd({ storage: "mysql" }));
  assert.ok(m.includes("sysrc mysql_enable=YES\nservice mysql-server restart\nmariadb <<EOF\n"));
  assert.ok(m.includes("IDENTIFIED BY '$(cat /var/db/authelia/secrets/MYSQL_PASSWORD)';"));
  const r = file("setup", freebsd({ sessions: "redis" }));
  assert.ok(r.includes(`(umask 027 && printf 'requirepass %s\\n' "$(cat /var/db/authelia/secrets/REDIS_PASSWORD)" > /usr/local/etc/redis-authelia.conf)\nchgrp redis /usr/local/etc/redis-authelia.conf\n`));
  assert.ok(r.includes("grep -qxF 'include /usr/local/etc/redis-authelia.conf' /usr/local/etc/redis.conf || echo 'include /usr/local/etc/redis-authelia.conf' >> /usr/local/etc/redis.conf\nservice redis restart\n"));
});

test("freebsd's proxies use the ports' paths and serve the example page from /usr/local/www", () => {
  const s = file("setup", freebsd());
  assert.ok(s.includes("install -d /usr/local/etc/nginx/conf.d /usr/local/etc/nginx/snippets\ncat > /usr/local/etc/nginx/nginx.conf <<'EOF'\nuser www;\n"));
  assert.ok(s.includes("    include /usr/local/etc/nginx/conf.d/*.conf;\n"));
  assert.ok(s.includes("install -d /usr/local/www/secure\n"));
  assert.ok(file("setup", debian()).includes("install -d /var/www/secure\n"));
  assert.ok(file("setup", arch()).includes("cat > /etc/nginx/nginx.conf <<'EOF'\nuser http;\n"));
  const site = file("nginx-site", freebsd());
  assert.ok(site.includes("include /usr/local/etc/nginx/snippets/ssl.conf;"));
  assert.doesNotMatch(site, /(?<!local)\/etc\/nginx/);
  assert.ok(site.includes("root /usr/local/www/secure;"));
  assert.ok(file("nginx-ssl", freebsd()).includes("ssl_certificate /usr/local/etc/ssl/authelia/public.crt;"));
  assert.ok(file("start", freebsd()).includes("install -m 0644 nginx/snippets/*.conf /usr/local/etc/nginx/snippets/\ninstall -m 0644 nginx/conf.d/default.conf /usr/local/etc/nginx/conf.d/default.conf\n"));
  assert.ok(file("caddy", freebsd({ proxy: "caddy" })).includes("\troot * /usr/local/www/secure\n"));
  assert.ok(file("start", freebsd({ proxy: "caddy" })).includes("install -m 0644 caddy/Caddyfile /usr/local/etc/caddy/Caddyfile\n"));
  assert.ok(file("start", freebsd()).includes(`grep -qF "\${HOSTS}" /etc/hosts || echo "\${HOSTS}" >> /etc/hosts\n`));
});

test("freebsd's nginx gets let's encrypt certificates through the webroot and renews them from periodic", () => {
  assert.ok(file("setup", freebsd({ certificates: "letsencrypt" })).includes("sysrc -f /etc/periodic.conf weekly_certbot_enable=YES\n"));
  const st = file("start", freebsd({ certificates: "letsencrypt", users: "lldap" }));
  assert.ok(st.includes("if [ ! -f /usr/local/etc/letsencrypt/live/example.com/fullchain.pem ]; then\n  install -d /usr/local/www/letsencrypt\n"));
  assert.ok(st.includes("> /usr/local/etc/nginx/conf.d/default.conf\n  service nginx restart\n  certbot certonly --webroot -w /usr/local/www/letsencrypt \\\n"));
  assert.ok(st.includes("    -d 'lldap.example.com' \\\n"));
  assert.ok(st.includes("--cert-name 'example.com' --deploy-hook 'service nginx reload'\n"));
  assert.ok(file("nginx-ssl", freebsd({ certificates: "letsencrypt" })).includes("ssl_certificate /usr/local/etc/letsencrypt/live/example.com/fullchain.pem;\n"));
  assert.ok(file("nginx-site", freebsd({ certificates: "letsencrypt" })).includes("root /usr/local/www/letsencrypt;"));
});

test("freebsd's lldap reads the guide's configuration and its secrets through an env file", () => {
  assert.ok(file("lldap-config", freebsd({ users: "lldap" })).includes('database_url = "sqlite:///usr/local/lldap_server/users.db?mode=rwc"\n'));
  assert.equal(open.files.find((f) => f.name === "lldap-env").path, "lldap/lldap.env");
  assert.equal(file("lldap-env", freebsd({ users: "lldap" })), "LLDAP_JWT_SECRET_FILE=/var/db/authelia/secrets/LLDAP_JWT_SECRET\nLLDAP_KEY_SEED_FILE=/var/db/authelia/secrets/LLDAP_KEY_SEED\nLLDAP_LDAP_USER_PASS_FILE=/var/db/authelia/secrets/LLDAP_ADMIN_PASSWORD\n");
  const s = file("setup", freebsd({ users: "lldap", storage: "postgres", sessions: "redis" }));
  const own = "/var/db/authelia/secrets/LLDAP_JWT_SECRET /var/db/authelia/secrets/LLDAP_KEY_SEED /var/db/authelia/secrets/LLDAP_ADMIN_PASSWORD";
  assert.ok(s.includes(`chmod 0600 /var/db/authelia/secrets/*\nchgrp ldap /var/db/authelia /var/db/authelia/secrets ${own}\nchmod 0640 ${own}\nchmod 0710 /var/db/authelia /var/db/authelia/secrets\n`));
  assert.ok(s.indexOf("chmod 0600 /var/db/authelia/secrets/*") > s.lastIndexOf("secret REDIS_PASSWORD"));
  assert.ok(s.indexOf("chmod 0600 /var/db/authelia/secrets/*") > s.lastIndexOf("secret POSTGRES_PASSWORD"));
  const st = file("start", freebsd({ users: "lldap" }));
  assert.ok(st.includes("install -m 0640 -g ldap lldap/lldap_config.toml /usr/local/lldap_server/lldap_config.toml\ninstall -m 0644 lldap/lldap.env /usr/local/etc/lldap.env\nservice lldap restart\nsh lldap/bootstrap.sh\n"));
  assert.ok(st.indexOf("sh lldap/bootstrap.sh") < st.indexOf("service authelia restart"));
  assert.ok(file("lldap-bootstrap", freebsd({ users: "lldap" })).includes("jq -n --rawfile p /var/db/authelia/secrets/LLDAP_ADMIN_PASSWORD"));
});

test("freebsd lets ldap through authelia's state folder to its own secrets", () => {
  const s = file("setup", freebsd({ users: "lldap" }));
  assert.ok(s.includes("chgrp ldap /var/db/authelia /var/db/authelia/secrets /var/db/authelia/secrets/LLDAP_JWT_SECRET"));
  assert.ok(s.includes("chmod 0710 /var/db/authelia /var/db/authelia/secrets\n"));
  assert.ok(!file("setup", freebsd()).includes("chgrp ldap"));
});

test("the lldap bootstrap refuses a password lldap would reject before it creates the user", () => {
  const s = file("lldap-bootstrap", arch({ users: "lldap" }));
  const check = s.indexOf(`[ "$(wc -c < "$2")" -ge 8 ] || { echo "The password in $2 must be at least 8 characters: delete it and run setup.sh again." >&2; exit 1; }`);
  assert.ok(check > 0);
  assert.ok(check < s.indexOf("createUser"));
});

test("debian stops when slapd already serves another domain", () => {
  const s = file("setup", debian({ users: "openldap", ldapui: "lam" }));
  const check = s.indexOf("suffix=\"$(ldapsearch -Q -LLL -Y EXTERNAL -H ldapi:/// -b 'olcDatabase={1}mdb,cn=config' -s base olcSuffix | sed -n 's/^olcSuffix: //p')\"\n[ \"${suffix}\" = 'dc=example,dc=com' ] || { echo \"slapd already serves ${suffix}: remove it with 'apt-get purge slapd' and run this again to use dc=example,dc=com.\" >&2; exit 1; }\n");
  assert.ok(check > s.indexOf("apt-get install -y slapd ldap-utils"));
  assert.ok(check < s.indexOf("ldapmodify"));
});

test("debian stops when lam's files can't be read rather than leaving its defaults", () => {
  const s = file("setup", debian({ users: "openldap", ldapui: "lam" }));
  assert.ok(s.includes('elif [ $? -ne 1 ]; then\n  echo "Could not read LAM\'s configuration in /var/lib/ldap-account-manager/config/lam.conf." >&2\n  exit 1\nfi\n'));
});
