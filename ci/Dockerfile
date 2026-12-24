# The tools of the pipeline, then the checks, run on a copy of the tree.
# docker build --target test -f ci/Dockerfile . runs them on any machine.
FROM golang:1.27-trixie AS tools
RUN apt-get update \
 && apt-get install -y --no-install-recommends clang nodejs python3 \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

FROM tools AS test
COPY . .
RUN ci/check.sh
