# xds-envoy-proxy: HAProxy 3.4.0 reverse proxy for plane-a / plane-b HTTP :8000
FROM chunhui2001/debian_13.10:zh-CN
LABEL org.opencontainers.image.title="xds-envoy-proxy-haproxy-3.4.0"

### 查看系统版本
# cat /etc/issue
### Linux内核版本
# cat /proc/version
# uname -a
# uname -s
# uname -m
# cat /etc/os-release
# haproxy -v
# haproxy -c -f /usr/local/etc/haproxy/haproxy.cfg

ENV HAPROXY_VERSION=3.4.0 \
    HAPROXY_URL=https://www.haproxy.org/download/3.4/src/haproxy-3.4.0.tar.gz \
    HAPROXY_SHA256=9298f565c2a9ba8a4e7f89c54be2c5d3fd960b5b304eb5515e15d29d2c15d4f7 \
    PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

RUN set -eux; \
groupadd --gid 99 --system haproxy; \
useradd \
--gid haproxy \
--home-dir /var/lib/haproxy \
--no-create-home \
--system \
--uid 99 \
haproxy; \
mkdir -p /var/lib/haproxy; \
chown haproxy:haproxy /var/lib/haproxy; \
\
apt-get update -y; \
apt-get install -y --no-install-recommends \
liblua5.4-dev \
libpcre2-dev \
socat; \
rm -rf /var/lib/apt/lists/*; \
wget -O /tmp/haproxy.tar.gz "$HAPROXY_URL"; \
echo "${HAPROXY_SHA256} */tmp/haproxy.tar.gz" | sha256sum -c -; \
mkdir -p /usr/src/haproxy; \
tar -xzf /tmp/haproxy.tar.gz -C /usr/src/haproxy --strip-components=1; \
rm -f /tmp/haproxy.tar.gz; \
\
makeOpts=' \
  TARGET=linux-glibc \
  USE_GETADDRINFO=1 \
  USE_LUA=1 LUA_INC=/usr/include/lua5.4 \
  USE_OPENSSL=1 \
  USE_PCRE2=1 USE_PCRE2_JIT=1 \
  USE_PROMEX=1 \
  USE_PTHREAD_EMULATION=1 \
  USE_QUIC=1 \
'; \
dpkgArch="$(dpkg --print-architecture)"; \
case "$dpkgArch" in \
  armel) makeOpts="$makeOpts ADDLIB=-latomic" ;; \
esac; \
nproc="$(nproc)"; \
eval "make -C /usr/src/haproxy -j '$nproc' all $makeOpts"; \
eval "make -C /usr/src/haproxy install-bin $makeOpts"; \
\
mkdir -p /usr/local/etc/haproxy/conf.d; \
cp -R /usr/src/haproxy/examples/errorfiles /usr/local/etc/haproxy/errors; \
rm -rf /usr/src/haproxy; \
apt-get clean; \
apt-get autoclean; \
haproxy -v

COPY docker/haproxy/docker-entrypoint.sh /usr/local/bin/
COPY config/haproxy-plane.cfg /usr/local/etc/haproxy/haproxy.cfg

RUN chmod +x /usr/local/bin/docker-entrypoint.sh

# https://www.haproxy.org/download/1.8/doc/management.txt
# graceful stop is triggered by SIGUSR1
STOPSIGNAL SIGUSR1

ENTRYPOINT ["docker-entrypoint.sh"]

USER haproxy

WORKDIR /var/lib/haproxy

CMD ["haproxy", "-f", "/usr/local/etc/haproxy/haproxy.cfg"]

# docker build --pull=false -f docker/haproxy/Dockerfile . -t xds-envoy-plane:haproxy
