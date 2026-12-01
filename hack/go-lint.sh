#!/bin/sh
set -ex

if [ "${IS_CONTAINER}" != "" ] || [ "${OPENSHIFT_CI}" != "" ]; then
    # The repository is a multi-module workspace: lint the root module
    # and the nested api and daemon modules in turn.
    for module in . ./api ./daemon; do
        echo "==> linting ${module}"
        (cd "${module}" && golangci-lint run "${@}")
    done
else
    podman run --rm \
        --env IS_CONTAINER=TRUE \
        --volume "${PWD}:/app:z" \
        --workdir /app \
        docker.io/golangci/golangci-lint:v2.10.1 \
        golangci-lint run "${@}"
fi
