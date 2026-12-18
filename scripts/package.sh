#!/bin/bash
# Packages what scripts/build.sh built: dist/release/wait2calm-<version>-<os>-<arch>.tar.gz for every system in
# dist, with the binary, the README and the license in it, and a SHA256SUMS file of the packages.
set -e
DIR="$(dirname $(realpath $0))"
ROOT=${DIR}/..
DIST=${ROOT}/dist
RELEASE=${DIST}/release

VERSION=$(cut -d' ' -f1 ${DIST}/version.txt)

rm -rf ${RELEASE}
mkdir -p ${RELEASE}

for binary in ${DIST}/*/*/wait2calm
do
    arch=$(basename $(dirname ${binary}))
    os=$(basename $(dirname $(dirname ${binary})))
    name=wait2calm-${VERSION}-${os}-${arch}
    stage=${RELEASE}/${name}
    mkdir ${stage}
    cp ${binary} ${ROOT}/README.md ${ROOT}/LICENSE ${stage}/
    mkdir ${stage}/docs
    cp ${ROOT}/docs/*.png ${stage}/docs/
    tar -C ${RELEASE} -czf ${RELEASE}/${name}.tar.gz ${name}
    rm -rf ${stage}
done

cd ${RELEASE}
sha256sum *.tar.gz > SHA256SUMS
cat SHA256SUMS
