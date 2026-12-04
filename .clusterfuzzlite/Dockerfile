# ClusterFuzzLite builder image, pinned to an immutable digest.
# See https://google.github.io/clusterfuzzlite/
FROM gcr.io/oss-fuzz-base/base-builder-go@sha256:ca966088ca6123e9c28321807fe102f2a55f7bcbf71eb016959ff6dbaec37219

# Source is mounted/copied by the ClusterFuzzLite action.
COPY . "$SRC/trace"
WORKDIR "$SRC/trace"

COPY .clusterfuzzlite/build.sh "$SRC/build.sh"
