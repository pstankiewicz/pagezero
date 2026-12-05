//go:build cgo

// Compiles one file of the vendored libresidfp (third_party/libresidfp, see
// third_party/README.md) as part of this package.

// Floating point results must not depend on fused multiply-add.
#pragma STDC FP_CONTRACT OFF

#include "../../third_party/libresidfp/src/resample/SincResampler.cpp"
