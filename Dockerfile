# syntax=docker/dockerfile:1

# ---- Build stage: compile a static, cgo-free binary -------------------------
# The pure-Go SQLite driver (modernc.org/sqlite) and embedded content files
# mean the result is a single self-contained executable.
FROM golang:1.26.11-alpine3.23 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X github.com/mynameis-nigel/ssh-chess/internal/version.Version=${VERSION}" \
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

# Fetch the two NNUE nets ourselves, before make, pinned by full SHA-256.
#
# Left to itself, profile-build runs scripts/net.sh, which tries
# tests.stockfishchess.org first with busybox wget (no retries, no sensible
# timeout). When that host is slow or unreachable from a CI runner, net.sh's
# failed `wget -qO- url > file` still leaves an empty file behind, the script
# takes the file's existence as success and never tries its GitHub mirror, and
# the build carries on with no net embedded. It then fails 15+ minutes later at
# "Running benchmark for pgo-build" with nothing in the log saying why. That
# happened on main on 2026-11-21.
#
# Fetching here, from the GitHub mirror first with retries and a timeout, and
# checking each file against a pinned hash, means net.sh finds valid files and
# skips its own download ("Existing ... validated, skipping download"). The
# grep fails the build if a new SF_VERSION wants different nets, so these pins
# are bumped together with it rather than silently going stale.
ARG SF_NET_BIG=nn-1c0000000000.nnue
ARG SF_NET_BIG_SHA256=1c0000000000a67d629999d932d0c373f7450ce43cd12d0562868f4eaf9ae2ad
ARG SF_NET_SMALL=nn-37f18f62d772.nnue
ARG SF_NET_SMALL_SHA256=37f18f62d772f3107e1d6aaca3898c130c3c86f2ab63e6555fbbca20635a899d
RUN set -eu; \
    for spec in "${SF_NET_BIG} ${SF_NET_BIG_SHA256}" "${SF_NET_SMALL} ${SF_NET_SMALL_SHA256}"; do \
        set -- $spec; \
        grep -q "\"$1\"" evaluate.h \
            || { echo "evaluate.h in ${SF_VERSION} does not use $1; update the SF_NET_* pins" >&2; exit 1; }; \
        for url in \
            "https://raw.githubusercontent.com/official-stockfish/networks/master/$1" \
            "https://tests.stockfishchess.org/api/nn/$1"; do \
            rm -f "$1"; \
            if curl -fsSL --retry 5 --retry-all-errors --connect-timeout 20 --max-time 300 \
                    -o "$1" "$url" \
                && [ "$(sha256sum "$1" | cut -d' ' -f1)" = "$2" ]; then \
                echo "fetched and verified $1 from $url"; \
                break; \
            fi; \
            echo "could not fetch a valid $1 from $url" >&2; \
            rm -f "$1"; \
        done; \
        [ -f "$1" ] || { echo "no valid copy of $1 from any mirror" >&2; exit 1; }; \
    done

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

# ---- Litestream: pinned, built from source ----------------------------------
# Upstream's prebuilt image is built against whatever Go patch release was
# current the day that tag shipped, which made it the only thing in this image
# we were not compiling ourselves — and, predictably, the only thing the
# release scan ever found. 0.5.12 shipped Go 1.25.11's stdlib and a grpc /
# x-crypto / x-net set with fixed HIGH advisories against them; `scan
# published image` fails the release on HIGH, so a stale upstream binary was
# holding up deploys of unrelated changes.
#
# Bumping the tag alone did not fix that: 0.5.17 still pinned x/crypto v0.52.0,
# x/net v0.55.0 and grpc v1.82.1. Upstream caught up on those in 0.5.19, but
# the reason to build here stands: it puts litestream on the same toolchain as
# the game binary (so stdlib fixes arrive with the builder bump above, once,
# for both) and lets any transitive bump upstream has not taken yet be
# reviewed as a diff (lz4, as of 0.5.19 — see build/litestream/go.mod).
#
# The version and every transitive checksum live in build/litestream/go.mod
# and go.sum — a build-only module that nothing imports. Nothing is vendored
# and no source is patched; only dependency versions differ from upstream's.
FROM golang:1.26.11-alpine3.23 AS litestream

WORKDIR /litestream

# go.mod/go.sum alone, so the dependency download caches independently of the
# game's source tree — this stage rebuilds only when the pin changes.
COPY build/litestream/go.mod build/litestream/go.sum ./
RUN go mod download

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
        -o /out/litestream github.com/benbjohnson/litestream/cmd/litestream

# ---- Runtime stage ----------------------------------------------------------
# alpine:3, not distroless: per the canonical fleet durability doc
# (../ssh-arcadelobby/docs/06-fleet-data-durability.md), the entrypoint needs
# a shell to seed the host key and hand off to litestream. The rest
# of the hardening (non-root, read-only rootfs, dropped capabilities) is
# unchanged and enforced in docker-compose.yml.
FROM alpine:3.22

# libstdc++ (which pulls libgcc) is here for Stockfish, not for the game
# binary — see the note in the stockfish stage. Removing it turns every bot
# move into "Error relocating ... symbol not found".
RUN apk add --no-cache ca-certificates libstdc++ && \
    addgroup -g 65532 nonroot && \
    adduser -D -H -u 65532 -G nonroot nonroot

COPY --from=litestream /out/litestream /usr/local/bin/litestream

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
# HOME: the nonroot user has no /home/nonroot and cannot create one (/home is
# root-owned). Nothing requires it now that mc is gone, but a read-only rootfs
# with HOME unset is a footgun for any tool added later, so it stays pointed at
# the tmpfs.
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
