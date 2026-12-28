# O Caddyfile vai dentro da imagem: o Coolify não mantém os arquivos do repositório no servidor.
FROM caddy:2-alpine
COPY deployments/docker/proxy.Caddyfile /etc/caddy/Caddyfile
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 CMD ["wget", "-q", "--spider", "http://127.0.0.1/favicon.svg"]
