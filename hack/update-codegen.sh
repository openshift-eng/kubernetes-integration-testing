#!/bin/sh
set -ex

# The CR types live in the nested api module, so controller-gen has to
# run with that module as its working directory. The tool itself is a
# dependency of the root module: it is built from there first, which
# keeps controller-tools out of the api module's dependency graph.
API_MODULE="api"
API_DIR="v1alpha1"
CRD_OUTPUT="manifests"

if [ "${IS_CONTAINER}" != "" ] || [ "${OPENSHIFT_CI}" != "" ]; then
    CONTROLLER_GEN="${PWD}/bin/controller-gen"
    go build -o "${CONTROLLER_GEN}" sigs.k8s.io/controller-tools/cmd/controller-gen

    cd "${API_MODULE}"

    "${CONTROLLER_GEN}" \
        object \
        paths="./${API_DIR}/..."

    "${CONTROLLER_GEN}" \
        crd \
        paths="./${API_DIR}/..." \
        output:crd:dir="${CRD_OUTPUT}"
else
    podman run --rm \
        --env IS_CONTAINER=TRUE \
        --volume "${PWD}:/app:z" \
        --workdir /app \
        docker.io/golang:1.26 \
        sh -c "./hack/update-codegen.sh"
fi
