# The tools of the pipeline, then two stages that work on a copy of the tree.
# podman build --target test -f ci/Dockerfile . runs the checks, and
# podman build --target release --output release -f ci/Dockerfile . writes the
# files of a release into release/, as release.sh does. docker takes the same
# arguments.
# golang:1.27-trixie, Go 1.27.5, on 2026-12-26
FROM docker.io/library/golang@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS tools
RUN apt-get update \
 && apt-get install -y --no-install-recommends binaryen clang gcc-aarch64-linux-gnu gcc-mingw-w64-x86-64 libc6-dev-arm64-cross libclang-rt-dev-wasm32 lld nodejs python3 python3-pip ruby ruby-minitest wasi-libc xz-utils \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

FROM tools AS test
COPY . .
RUN ci/check.sh

# --build-arg FORCE=1 builds a commit that origin lacks.
FROM tools AS pack
ARG FORCE=
COPY . .
RUN ./release.sh ${FORCE:+--force}

FROM scratch AS release
COPY --from=pack /src/release/ /
