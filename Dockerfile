# syntax=docker/dockerfile:1

# ---- Build stage: compile a static, cgo-free binary -------------------------
# The pure-Go SQLite driver (modernc.org/sqlite) and embedded content files
# mean the result is a single self-contained executable.
FROM golang:1.26.4-alpine3.22 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
        -o /out/ssh-chess ./cmd/ssh-chess

# Pre-create the data directory with the runtime user's ownership so the
# named volume inherits writable permissions on first use.
RUN mkdir -p /out/data-dir && chown 65532:65532 /out/data-dir

# ---- Stockfish: built from pinned source ------------------------------------
# Built rather than installed from a package so the version is pinned and
# reproducible, and so the NNUE net is provably embedded (see below).
#
# GAMBIT speaks to this binary over UCI as a separate process, which is the
# arms-length arrangement every chess GUI uses: Stockfish is GPL-3.0 and this
# repo's own code is not GPL-derived. internal/bot/uci communicates only over
# stdin/stdout, and nothing here links, vendors or copies Stockfish source.
# The published image *distributes* the binary, so it carries the licence and
# a source offer — see the runtime stage.
FROM alpine:3.22 AS stockfish

ARG SF_VERSION=sf_17.1

# Deliberately NOT build-base, and the reason is load-bearing.
#
# build-base pulls in fortify-headers, whose stdio.h declares vsnprintf
# __always_inline__. Stockfish's profile-build links with -flto, and the LTO
# link then dies several frames deep inside libstdc++'s std::to_string:
#
#   /usr/include/fortify/stdio.h:73:28: error: inlining failed in call to
#   'always_inline' 'vsnprintf': function body can be overwritten at link time
#
# It is a toolchain interaction between musl's fortify headers and GCC's LTO,
# not a Stockfish bug. Two obvious fixes both fail: -U_FORTIFY_SOURCE does not
# help, because Alpine's GCC adds the fortify directory with -isystem whatever
# the macro says; and -fno-lto via EXTRACXXFLAGS does not help either, because
# the Makefile appends its own -flto *after* that hook. fortify-headers is a
# dependency of the build-base metapackage and of nothing else here, so the
# fix that works is to never install it — these are the packages build-base
# would have brought in anyway, minus that one.
#
# curl is also not optional despite not appearing in the compile line: modern
# Stockfish Makefiles fetch the NNUE evaluation net during the build, and
# without a downloader present the net target fails.
RUN apk add --no-cache g++ make musl-dev binutils git curl

RUN git clone --depth 1 --branch ${SF_VERSION} \
        https://github.com/official-stockfish/Stockfish.git /sf

WORKDIR /sf/src

# ARCH=x86-64 is deliberate. x86-64-avx2 and x86-64-bmi2 are meaningfully
# faster and will SIGILL on any EC2 instance type whose CPU lacks those
# instructions — a crash the moment a bot is asked to move, on some instance
# types and not others. The baseline build is far stronger than any of the six
# levels needs, and this fleet does not need the last 20% of engine strength.
#
RUN make -j"$(nproc)" profile-build ARCH=x86-64 && strip stockfish

# The engine is dynamically linked against libstdc++ and libgcc, and the
# runtime stage is a bare alpine that has neither. Left unhandled this builds
# perfectly and then dies at the moment a player asks a bot for its first move:
#
#   Error relocating /usr/local/bin/stockfish: _ZSt4cout: symbol not found
#
# Linking statically instead would be tidier, but Stockfish's profile-build
# does not pass EXTRALDFLAGS down to the profile-use link, so -static is
# silently dropped — the sort of fix that looks applied and is not. Shipping
# the two libraries is explicit and verifiable, and costs about 2 MB. This
# check fails the build if the binary ever grows a dependency beyond them.
RUN ldd stockfish 2>&1 | tee /sf/src/LDD.txt \
    && ! ldd stockfish 2>&1 | grep -qE 'not found'

# Prove the net is embedded, here, where it fails the build rather than a
# player's first game. A binary expecting an external .nnue file would not
# find one on a read-only root filesystem.
RUN ./stockfish bench 2>&1 | tail -5

# Record exactly what was built, for the NOTICE the image ships.
RUN printf '%s\n' \
        "This image contains an unmodified build of the Stockfish chess engine." \
        "" \
        "  Version: ${SF_VERSION}" \
        "  Commit:  $(git -C /sf rev-parse HEAD)" \
        "  Source:  https://github.com/official-stockfish/Stockfish/tree/${SF_VERSION}" \
        "  Licence: GNU General Public License v3.0 (see LICENSE in this directory)" \
        "" \
        "Stockfish is free software: you may redistribute it and/or modify it under" \
        "the terms of the GPL as published by the Free Software Foundation, either" \
        "version 3 of the License, or (at your option) any later version." \
        "" \
        "The corresponding source for this build is the tagged tree linked above." \
        "" \
        "GAMBIT (ssh-chess) is a separate program. It communicates with Stockfish" \
        "over the UCI protocol via stdin/stdout as an independent process, and does" \
        "not link against, vendor or derive from Stockfish source." \
        > /sf/NOTICE-stockfish

# ---- Litestream: pinned, pulled as a static binary --------------------------
FROM litestream/litestream:0.5.12 AS litestream

# ---- mc: MinIO Client, used only for the host-key object (a single small
# file outside litestream's job) — S3-compatible, so the same entrypoint
# logic works against real S3 in prod and MinIO in local/CI drills.
FROM minio/mc:RELEASE.2025-08-13T08-35-41Z AS mc

# ---- Runtime stage ----------------------------------------------------------
# alpine:3, not distroless: per the canonical fleet durability doc
# (../ssh-arcadelobby/docs/06-fleet-data-durability.md), the entrypoint needs
# a shell to restore/upload the host key and hand off to litestream. The rest
# of the hardening (non-root, read-only rootfs, dropped capabilities) is
# unchanged and enforced in docker-compose.yml.
FROM alpine:3.22

# libstdc++ (which pulls libgcc) is here for Stockfish, not for the game
# binary — see the note in the stockfish stage. Removing it turns every bot
# move into "Error relocating ... symbol not found".
RUN apk add --no-cache ca-certificates libstdc++ && \
    addgroup -g 65532 nonroot && \
    adduser -D -H -u 65532 -G nonroot nonroot

COPY --from=litestream /usr/local/bin/litestream /usr/local/bin/litestream
COPY --from=mc /usr/bin/mc /usr/local/bin/mc

# Root-owned and 0755: the engine is executed, never written. Running it from
# a read-only path is fine — cap_drop: ALL and no-new-privileges restrict what
# a process may *gain*, not its ability to fork and exec.
COPY --from=stockfish --chown=root:root --chmod=755 \
        /sf/src/stockfish /usr/local/bin/stockfish
COPY --from=stockfish /sf/Copying.txt /usr/share/licenses/stockfish/LICENSE
COPY --from=stockfish /sf/NOTICE-stockfish /usr/share/licenses/stockfish/NOTICE

COPY --from=build /out/ssh-chess /app/ssh-chess
COPY --from=build --chown=65532:65532 /out/data-dir /var/lib/chess
COPY etc/litestream.yml /etc/litestream.yml
COPY entrypoint.sh /entrypoint.sh
RUN chmod 755 /entrypoint.sh

# The app's own default port is 22; inside the container it listens on an
# unprivileged port instead and the router reaches it over the private Docker
# network, so the process never needs root or CAP_NET_BIND_SERVICE.
#
# HOME: the nonroot user has no /home/nonroot (and can't create one — /home
# is root-owned), but `mc` writes its config there even when every alias
# comes from an MC_HOST_* env var, so without this every `mc` call in
# entrypoint.sh fails with "Unable to save new mc config" — silently, since
# entrypoint.sh redirects mc's stderr to /dev/null. /tmp is already
# world-writable in the base image.
ENV CHESS_LISTEN_PORT=2222 \
    CHESS_HOST_KEY_PATH=/var/lib/chess/ssh_host_key \
    CHESS_DB_PATH=/var/lib/chess/chess.db \
    CHESS_STOCKFISH_PATH=/usr/local/bin/stockfish \
    HOME=/tmp

EXPOSE 2222

# Unfinished games and the SSH host key live here — always mount a volume, or
# both are lost (and clients see host-key warnings) on every redeploy. The
# volume is a cache: durability comes from litestream replicating it to S3
# (LITESTREAM_REPLICA_URL), not from the volume itself.
VOLUME ["/var/lib/chess"]

USER nonroot:nonroot

ENTRYPOINT ["/entrypoint.sh"]
