<script setup lang="ts">
import { computed, ref } from "vue";
import CommandBlock from "@/components/CommandBlock.vue";
import HomeScene from "@/components/docs/HomeScene.vue";
import SegControl from "@/components/SegControl.vue";

const way = ref<"domain" | "ip">("domain");
const front = ref<"caddy" | "nginx">("caddy");
const typed = ref({ domain: "", ip: "" });
// What people paste: "https://pulse.example.com/", with or without spaces.
const clean = (v: string) => v.trim().replace(/^https?:\/\//i, "").replace(/[/:].*$/, "").replace(/[^\w.-]/g, "");
const domain = computed(() => clean(typed.value.domain) || "pulse.example.com");
const ip = computed(() => clean(typed.value.ip) || "<server-address>");
const url = computed(() => (way.value === "domain" ? `https://${domain.value}` : `http://${ip.value}:3210`));
const ready = computed(() => !!clean(typed.value[way.value]));

const tools = "docker compose version\ngit --version";
const install = computed(
  () => `git clone https://github.com/Frixorg/Pulse-Frix.git\ncd Pulse-Frix\nsudo bash installer/install.sh${way.value === "domain" ? ` --domain ${domain.value}` : ""}`,
);
const caddy = computed(
  () =>
    `sudo apt-get install -y caddy\nprintf '${domain.value} {\\n  reverse_proxy 127.0.0.1:3210\\n}\\n' | sudo tee -a /etc/caddy/Caddyfile\nsudo systemctl reload caddy`,
);
const nginx = computed(
  () => `map $http_upgrade $pulse_upgrade {
    default upgrade;
    ''      close;
}
server {
    listen 80;
    server_name ${domain.value};
    location / {
        proxy_pass http://127.0.0.1:3210;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $pulse_upgrade;
        proxy_read_timeout 1h;
        proxy_send_timeout 1h;
    }
}`,
);
const certbot = computed(() => `sudo nginx -t && sudo systemctl reload nginx\nsudo certbot --nginx -d ${domain.value}`);
</script>

<template>
  <div>
    <h1>Run Pulse on your own server</h1>
    <p class="lede">The dashboard, its database and everything it knows stay in your house. You look in with a browser, from any device.</p>
    <HomeScene class="scene" />

    <section id="install">
      <h2>Set it up</h2>
      <div class="ask">
        <SegControl v-model="way" label="How you will open Pulse" :options="[{ value: 'domain', label: 'With a domain' }, { value: 'ip', label: 'With the IP address' }]" />
        <label>
          {{ way === "domain" ? "Your domain" : "Your server's address" }}
          <input v-model="typed[way]" class="input" :placeholder="way === 'domain' ? 'pulse.example.com' : '203.0.113.10'" autocomplete="off" autocapitalize="off" spellcheck="false" />
        </label>
        <p>The steps below fill themselves in.</p>
      </div>

      <ol>
        <li v-if="way === 'domain'">
          <h3>Point the domain at your server</h3>
          <p>Where you bought the domain, open its DNS settings and add this record:</p>
          <dl>
            <div><dt>Type</dt><dd>A</dd></div>
            <div><dt>Name</dt><dd>{{ domain }}</dd></div>
            <div><dt>Value</dt><dd>your server's IP address</dd></div>
          </dl>
        </li>
        <li>
          <h3>Check that Docker is there</h3>
          <p>You need a Linux server you can sign in to, with Docker and git. Two version numbers mean you're ready.</p>
          <CommandBlock title="Your server" :code="tools" />
          <details>
            <summary>It says "command not found"</summary>
            <CommandBlock title="Your server" :code="'curl -fsSL https://get.docker.com | sudo sh\nsudo apt-get install -y git'" />
            <p>On Rocky, Alma or Fedora, write <code>dnf</code> instead of <code>apt-get</code>.</p>
          </details>
        </li>
        <li>
          <h3>Install Pulse</h3>
          <p>It looks around, shows what it will add, and asks first. Type <b>y</b> to agree. At the end it prints your email and password once, so save them.</p>
          <CommandBlock title="Your server" :code="install" />
          <p>It uses port 3210, or the next free one. If it printed another port, use that one below.</p>
        </li>
        <li v-if="way === 'domain'">
          <h3>Turn on HTTPS</h3>
          <p>Pulse never edits your web server, so this part is yours. Is one running on this server already?</p>
          <SegControl v-model="front" label="Your web server" :options="[{ value: 'caddy', label: 'No, nothing yet' }, { value: 'nginx', label: 'Yes, Nginx' }]" />
          <template v-if="front === 'caddy'">
            <p>Caddy is a small web server that gets the certificate by itself. Ports 80 and 443 need to be open.</p>
            <CommandBlock title="Your server" :code="caddy" />
          </template>
          <template v-else>
            <p>Save this as <code>/etc/nginx/conf.d/pulse.conf</code>:</p>
            <CommandBlock file title="pulse.conf" :code="nginx" />
            <p>Then load it and get a certificate:</p>
            <CommandBlock title="Your server" :code="certbot" />
          </template>
        </li>
        <li>
          <h3>Open it</h3>
          <p>Sign in with the email and password from the installer. This server is on the dashboard after about a minute, with nothing more to run.</p>
          <a v-if="ready" class="open" :href="url" target="_blank" rel="noopener noreferrer">Open {{ url }}</a>
          <p v-else><code>{{ url }}</code></p>
          <p v-if="way === 'ip'">If it does not open, allow port 3210 in your provider's firewall. This address is not encrypted, so use a domain when you can.</p>
        </li>
      </ol>
    </section>
  </div>
</template>

<style scoped>
p.lede {
  font-size: clamp(18px, 2.2vw, 21px);
  line-height: 1.5;
}
.scene {
  margin: 34px 0 10px;
}
.ask {
  display: grid;
  gap: 16px;
  justify-items: start;
  margin: 22px 0 40px;
  padding: 22px;
  border: 1px solid var(--pulse-border);
  border-radius: 20px;
  background: var(--pulse-solid);
}
.ask p {
  margin: -6px 0 0;
  font-size: 15px;
}
label {
  display: grid;
  gap: 7px;
  width: 100%;
  font-size: 15px;
  font-weight: 500;
}
.input {
  min-height: 50px;
  font: 16px var(--pulse-font-mono);
}
ol {
  margin: 0;
  padding: 0;
  list-style: none;
  counter-reset: step;
}
li {
  position: relative;
  padding: 0 0 38px 58px;
  counter-increment: step;
}
li::before {
  content: counter(step);
  position: absolute;
  left: 0;
  top: 0;
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-size: 17px;
  font-weight: 700;
}
/* The line that leads on to the next step. */
li:not(:last-child)::after {
  content: "";
  position: absolute;
  left: 17px;
  top: 46px;
  bottom: 10px;
  width: 2px;
  background: var(--pulse-border);
}
li h3 {
  margin: 0 0 8px;
  padding-top: 5px;
  line-height: 1.25;
}
li p {
  margin-bottom: 14px;
}
li .term,
li .seg {
  margin-bottom: 16px;
}
.seg {
  width: fit-content;
}
dl {
  margin: 0;
  overflow: hidden;
  border: 1px solid var(--pulse-border);
  border-radius: 14px;
  background: var(--pulse-solid);
}
dl div {
  display: grid;
  grid-template-columns: 84px minmax(0, 1fr);
  padding: 12px 18px;
}
dl div + div {
  border-top: 1px solid var(--pulse-border);
}
dt {
  font-size: 15px;
  color: var(--pulse-text-muted);
}
dd {
  margin: 0;
  font: 15px var(--pulse-font-mono);
  overflow-wrap: anywhere;
}
summary {
  width: fit-content;
  margin-bottom: 12px;
  font-size: 16px;
  font-weight: 500;
  cursor: pointer;
}
.open {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  min-height: 48px;
  margin-bottom: 14px;
  padding: 6px 24px;
  border-radius: 24px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-size: 16px;
  font-weight: 700;
  overflow-wrap: anywhere;
  text-decoration: none;
}
@media (max-width: 640px) {
  li {
    padding-left: 0;
  }
  li::after {
    display: none;
  }
  li h3 {
    padding: 5px 0 0 50px;
    margin-bottom: 16px;
  }
}
</style>
