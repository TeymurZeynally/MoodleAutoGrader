# Dolos (MIT, Ghent University) with a small HTTP wrapper. The service has no network access in compose (internal network).
# Dolos v2.10.0, pinned by digest. Node may take 3 GB of the 4 GB the service has (by default about 2 GB).
FROM ghcr.io/dodona-edu/dolos-cli@sha256:64ca9827208a4893975a9a2adcc22a8f16c53341f773f4139c1410cf948930af
COPY server.mjs /srv/server.mjs
USER 1000:1000
ENTRYPOINT ["node", "--max-old-space-size=3072", "/srv/server.mjs"]
