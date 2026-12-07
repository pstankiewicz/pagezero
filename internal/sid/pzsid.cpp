//go:build cgo

// The C interface over reSIDfp (see pzsid.h). reSIDfp is GPL-2.0-or-later;
// see third_party/README.md for the version that is vendored.

#include "pzsid.h"

#include <cmath>
#include <cstring>
#include <new>
#include <vector>

#include "VoiceTap.h"
#include "residfp/residfp.h"
#include "siddefs-fp.h"

using namespace reSIDfp;

struct pz_sid {
    residfp chip;
    bool muted[3] = {false, false, false};
    unsigned char control[3] = {0, 0, 0}; // last control register values written
    bool sampled = false;
    int method = PZ_RESAMPLE_SINC;
    double clockHz = 0;
    double rateHz = 0;
    bool scope = false;
    reSIDfp::VoiceTap tap;
    std::vector<short> scopeBuf; // voice samples not taken yet, three per sample
};

namespace {

// The control registers of the three voices.
const unsigned kControl[3] = {0x04, 0x0B, 0x12};

// A muted voice keeps test, ring and sync but loses gate and waveform.
unsigned char maskControl(unsigned char v) { return v & 0x0E; }

bool validModel(int m) { return m == PZ_SID_6581 || m == PZ_SID_8580; }

ChipModel toModel(int m) { return m == PZ_SID_8580 ? CSG8580 : MOS6581; }

}  // namespace

extern "C" {

const char *pz_sid_version(void) { return residfp_version_string; }

pz_sid *pz_sid_create(int model) {
    if (!validModel(model)) return nullptr;
    try {
        pz_sid *s = new pz_sid();
        if (!s->chip.setChipModel(toModel(model))) {
            delete s;
            return nullptr;
        }
        s->chip.reset();
        return s;
    } catch (...) {
        return nullptr;
    }
}

void pz_sid_destroy(pz_sid *s) { delete s; }

int pz_sid_set_model(pz_sid *s, int model) {
    if (!s || !validModel(model)) return 0;
    try {
        return s->chip.setChipModel(toModel(model)) ? 1 : 0;
    } catch (...) {
        return 0;
    }
}

int pz_sid_model(const pz_sid *s) {
    if (!s) return -1;
    return s->chip.getChipModel() == CSG8580 ? PZ_SID_8580 : PZ_SID_6581;
}

int pz_sid_set_sampling(pz_sid *s, double clock_hz, int method, double rate_hz) {
    if (!s) return 0;
    if (!(clock_hz >= 100000.0 && clock_hz <= 4000000.0)) return 0;
    if (!(rate_hz >= 8000.0 && rate_hz <= 192000.0)) return 0;
    SamplingMethod m;
    switch (method) {
    case PZ_RESAMPLE_DECIMATE: m = DECIMATE; break;
    case PZ_RESAMPLE_SINC: m = RESAMPLE; break;
    case PZ_RESAMPLE_NONE: m = NONE; break;
    default: return 0;
    }
    try {
        if (!s->chip.setSamplingParameters(clock_hz, m, rate_hz)) return 0;
    } catch (...) {
        return 0;
    }
    s->sampled = true;
    s->method = method;
    s->clockHz = clock_hz;
    s->rateHz = rate_hz;
    return 1;
}

void pz_sid_reset(pz_sid *s) {
    if (!s) return;
    s->chip.reset();
    std::memset(s->control, 0, sizeof s->control);
    s->scopeBuf.clear();
    s->tap.sum[0] = s->tap.sum[1] = s->tap.sum[2] = 0;
    s->tap.count = 0;
}

void pz_sid_write(pz_sid *s, unsigned reg, unsigned value) {
    if (!s) return;
    reg &= 0x1F;
    unsigned char v = static_cast<unsigned char>(value);
    for (int i = 0; i < 3; i++) {
        if (reg == kControl[i]) {
            s->control[i] = v;
            if (s->muted[i]) v = maskControl(v);
            break;
        }
    }
    s->chip.write(static_cast<int>(reg), v);
}

unsigned pz_sid_read(pz_sid *s, unsigned reg) {
    if (!s) return 0;
    return s->chip.read(static_cast<int>(reg & 0x1F));
}

unsigned pz_sid_peek(const pz_sid *s, unsigned reg) {
    if (!s) return 0;
    return s->chip.peek(static_cast<int>(reg & 0x1F));
}

void pz_sid_set_voice_mute(pz_sid *s, int voice, int mute) {
    if (!s || voice < 0 || voice > 2) return;
    bool m = mute != 0;
    if (s->muted[voice] == m) return;
    s->muted[voice] = m;
    unsigned char v = s->control[voice];
    s->chip.write(static_cast<int>(kControl[voice]), m ? maskControl(v) : v);
}

int pz_sid_voice_muted(const pz_sid *s, int voice) {
    if (!s || voice < 0 || voice > 2) return 0;
    return s->muted[voice] ? 1 : 0;
}

void pz_sid_enable_filter(pz_sid *s, int on) {
    if (s) s->chip.enableFilter(on != 0);
}

int pz_sid_max_samples(const pz_sid *s, unsigned cycles) {
    if (!s || !s->sampled) return -1;
    if (s->method == PZ_RESAMPLE_NONE) return static_cast<int>(cycles);
    // The resamplers step by the cycles per sample in 1/1024 truncated to an
    // integer (and the sinc one in two such stages, the intermediate rate
    // above the output rate), so they give up to about 0.2 % more samples
    // than the exact ratio: 1 % and 8 samples of margin (a fresh chip gave
    // 10184 samples for 216892 NTSC cycles at 48 kHz, 10180 by the ratio).
    double n = std::ceil(static_cast<double>(cycles) * s->rateHz / s->clockHz * 1.01) + 8.0;
    if (n > 2147483000.0) return -1;
    return static_cast<int>(n);
}

void pz_sid_clock_digital(pz_sid *s, unsigned cycles) {
    if (!s) return;
    try {
        s->chip.clockDigital(cycles);
    } catch (...) {
    }
}

int pz_sid_clock(pz_sid *s, unsigned cycles, short *buf, int cap) {
    if (!s || !s->sampled || (!buf && cycles > 0)) return -1;
    if (cycles == 0) return 0;
    int bound = pz_sid_max_samples(s, cycles);
    if (bound < 0 || cap < bound) return -1;
    try {
        if (!s->scope) return s->chip.clock(cycles, buf);
        const size_t old = s->scopeBuf.size();
        s->scopeBuf.resize(old + static_cast<size_t>(bound) * 3);
        s->tap.out = s->scopeBuf.data() + old;
        s->tap.cap = bound;
        s->tap.len = 0;
        const int n = s->chip.clock(cycles, buf);
        s->scopeBuf.resize(old + static_cast<size_t>(s->tap.len) * 3);
        s->tap.out = nullptr;
        s->tap.cap = 0;
        return n;
    } catch (...) {
        return -1;
    }
}

int pz_sid_scope_enable(pz_sid *s, int on) {
    if (!s) return 0;
    try {
        if (on) {
            s->scopeBuf.clear();
            s->tap = reSIDfp::VoiceTap();
            s->chip.setVoiceTap(&s->tap);
        } else {
            s->chip.setVoiceTap(nullptr);
            s->scopeBuf.clear();
            s->scopeBuf.shrink_to_fit();
        }
    } catch (...) {
        return 0;
    }
    s->scope = on != 0;
    return 1;
}

int pz_sid_scope_take(pz_sid *s, short *dst, int cap) {
    if (!s || !s->scope || cap < 0 || (!dst && cap > 0)) return 0;
    int have = static_cast<int>(s->scopeBuf.size() / 3);
    int n = have < cap ? have : cap;
    if (n > 0) {
        std::memcpy(dst, s->scopeBuf.data(), static_cast<size_t>(n) * 3 * sizeof(short));
        s->scopeBuf.erase(s->scopeBuf.begin(), s->scopeBuf.begin() + static_cast<size_t>(n) * 3);
    }
    return n;
}

}  // extern "C"
