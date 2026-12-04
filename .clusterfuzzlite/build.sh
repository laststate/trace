#!/bin/bash -eu
# Build native Go fuzzers for ClusterFuzzLite.
# https://google.github.io/clusterfuzzlite/

cd "$SRC/trace"

go mod download

MODULE="github.com/laststate/trace"

# Build every native Go fuzz target in the module.
# `compile_go_fuzzer` is provided by the CFL base-builder-go image.
compile_go_fuzzer "$MODULE/internal/lep" FuzzValidate       lep-fuzz-validate
compile_go_fuzzer "$MODULE/internal/lep" FuzzPayload        lep-fuzz-payload
compile_go_fuzzer "$MODULE/internal/lep" FuzzParseTLVs      lep-fuzz-parsetlvs
