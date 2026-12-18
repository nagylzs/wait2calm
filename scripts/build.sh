#!/bin/bash
# Builds wait2calm into dist/<os>/<arch>/wait2calm.
#
#   scripts/build.sh        for this machine
#   scripts/build.sh all    for every supported system
#
# The binaries are static (no cgo), so they run on any version of the system they are built for.
set -e
DIR="$(dirname $(realpath $0))"
DIST=${DIR}/../dist

if [ "$1" == "all" ]; then
    targets=(
        linux/386 linux/amd64 linux/arm linux/arm64
        freebsd/386 freebsd/amd64 freebsd/arm freebsd/arm64
        openbsd/386 openbsd/amd64 openbsd/arm openbsd/arm64
        darwin/amd64 darwin/arm64
    )
else
    eval $(go tool dist env)
    targets=($GOOS/$GOARCH)
fi

cmds=(wait2calm)

cd ${DIR}/..

# The version is the release tag (v*), or what git describes between two releases. The branch and the commit come
# from the CI when there is one (GitHub Actions, GitLab CI), from git otherwise.
BUILT=$(date +"%Y-%m-%dT%H:%M:%S")
VERSION=$(git describe --tags --match 'v*' --always --dirty)
BRANCH="$CI_COMMIT_BRANCH"
if [ "$GITHUB_REF_TYPE" == "branch" ]; then
    BRANCH="$GITHUB_REF_NAME"
fi
if [ -z "$BRANCH" ]; then
    BRANCH=$(git rev-parse --abbrev-ref HEAD)
fi
if [ "$BRANCH" == "HEAD" ]; then
    BRANCH=unset # a tag or a commit is checked out, not a branch
fi
COMMIT="${GITHUB_SHA:-$CI_COMMIT_SHA}"
if [ -z "$COMMIT" ]; then
    COMMIT=$(git rev-parse HEAD)
fi

set -x

mkdir -p ${DIST}
echo "$VERSION $BUILT $COMMIT" > ${DIST}/version.txt

for target in ${targets[@]}
do
    os=${target%/*}
    arch=${target#*/}
    output_dir=${DIST}/${os}/${arch}
    mkdir -p ${output_dir}
    for cmd in ${cmds[@]}
    do
        env GOOS=${os} GOARCH=${arch} CGO_ENABLED=0 \
            go build \
                -trimpath \
                -ldflags "
                    -X github.com/nagylzs/wait2calm/internal/version.Version=${VERSION}
                    -X github.com/nagylzs/wait2calm/internal/version.Built=${BUILT}
                    -X github.com/nagylzs/wait2calm/internal/version.Commit=${COMMIT}
                    -X github.com/nagylzs/wait2calm/internal/version.Branch=${BRANCH}" \
                -o ${output_dir}/${cmd} ./cmd/${cmd}
    done
done
