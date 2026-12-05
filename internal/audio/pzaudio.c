//go:build cgo

/*
 * pzaudio.c: see pzaudio.h. miniaudio (public domain / MIT-0, vendored in
 * third_party/miniaudio, see third_party/README.md) is compiled in here, with
 * only the device layer and the backends PageZero needs.
 */

#define MA_NO_DECODING
#define MA_NO_ENCODING
#define MA_NO_GENERATION
#define MA_NO_ENGINE
#define MA_NO_RESOURCE_MANAGER
#define MA_NO_NODE_GRAPH
#define MA_ENABLE_ONLY_SPECIFIC_BACKENDS
#define MA_ENABLE_WASAPI
#define MA_ENABLE_COREAUDIO
#define MA_ENABLE_PULSEAUDIO
#define MA_ENABLE_ALSA
#define MA_ENABLE_NULL
#define MINIAUDIO_IMPLEMENTATION
#include "../../third_party/miniaudio/miniaudio.h"

#include "pzaudio.h"

#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct pz_audio {
    short *buf;
    uint32_t mask;     /* capacity in samples minus 1 (a power of two minus 1) */
    int channels;
    int rate;

    /* Free-running sample counters; the writer owns wr, the callback rd. */
    _Atomic uint32_t wr;
    _Atomic uint32_t rd;
    _Atomic uint32_t clear_req; /* bumped by the writer, answered by the callback */
    uint32_t clear_seen;        /* the callback's copy */
    _Atomic uint32_t underruns;
    _Atomic int running;

    ma_context *ctx;
    ma_device *dev;
};

const char *pz_audio_version(void) { return MA_VERSION_STRING; }

pz_audio *pz_audio_new(int channels, int rate, int ring_frames) {
    if (channels < 1 || channels > 2) return NULL;
    if (rate < 8000 || rate > 192000) return NULL;
    if (ring_frames < 256 || ring_frames > (1 << 20) || (ring_frames & (ring_frames - 1)) != 0) return NULL;
    pz_audio *a = (pz_audio *)calloc(1, sizeof *a);
    if (!a) return NULL;
    size_t cap = (size_t)ring_frames * (size_t)channels;
    a->buf = (short *)calloc(cap, sizeof(short));
    if (!a->buf) {
        free(a);
        return NULL;
    }
    a->mask = (uint32_t)cap - 1;
    a->channels = channels;
    a->rate = rate;
    return a;
}

void pz_audio_delete(pz_audio *a) {
    if (!a) return;
    pz_audio_stop(a);
    free(a->buf);
    free(a);
}

/* Takes up to want samples out of the ring (a multiple of channels) and
 * zero-fills the rest. Returns the number of real samples. */
static int ring_read(pz_audio *a, short *out, int want) {
    uint32_t c = atomic_load_explicit(&a->clear_req, memory_order_acquire);
    if (c != a->clear_seen) {
        a->clear_seen = c;
        atomic_store_explicit(&a->rd, atomic_load_explicit(&a->wr, memory_order_acquire), memory_order_release);
    }
    uint32_t r = atomic_load_explicit(&a->rd, memory_order_relaxed);
    uint32_t w = atomic_load_explicit(&a->wr, memory_order_acquire);
    uint32_t avail = w - r;
    uint32_t n = (uint32_t)want;
    if (avail < n) n = avail;
    n -= n % (uint32_t)a->channels;
    for (uint32_t i = 0; i < n; i++) out[i] = a->buf[(r + i) & a->mask];
    atomic_store_explicit(&a->rd, r + n, memory_order_release);
    if (n < (uint32_t)want) memset(out + n, 0, ((size_t)want - n) * sizeof(short));
    return (int)n;
}

static void data_callback(ma_device *dev, void *out, const void *in, ma_uint32 frames) {
    (void)in;
    pz_audio *a = (pz_audio *)dev->pUserData;
    int want = (int)frames * a->channels;
    if (ring_read(a, (short *)out, want) < want) {
        atomic_fetch_add_explicit(&a->underruns, 1, memory_order_relaxed);
    }
}

int pz_audio_read_for_test(pz_audio *a, short *out, int count) {
    if (!a || !out || count < 0) return 0;
    return ring_read(a, out, count);
}

static void set_err(char *err, int errlen, const char *what, ma_result r) {
    if (err && errlen > 0) snprintf(err, (size_t)errlen, "%s: %s", what, ma_result_description(r));
}

static void close_device(pz_audio *a) {
    if (a->dev) {
        ma_device_uninit(a->dev); /* stops the callback first and waits for it */
        free(a->dev);
        a->dev = NULL;
    }
    if (a->ctx) {
        ma_context_uninit(a->ctx);
        free(a->ctx);
        a->ctx = NULL;
    }
}

int pz_audio_start(pz_audio *a, int backend, int buffer_ms, char *err, int errlen) {
    if (!a) return -1;
    if (atomic_load(&a->running)) return 0;
    if (!a->dev) {
        ma_result r;
        a->ctx = (ma_context *)calloc(1, sizeof(ma_context));
        a->dev = (ma_device *)calloc(1, sizeof(ma_device));
        if (!a->ctx || !a->dev) {
            free(a->ctx);
            free(a->dev);
            a->ctx = NULL;
            a->dev = NULL;
            if (err && errlen > 0) snprintf(err, (size_t)errlen, "out of memory");
            return -1;
        }
        ma_context_config cc = ma_context_config_init();
        if (backend == PZ_BACKEND_NULL) {
            ma_backend only[1] = {ma_backend_null};
            r = ma_context_init(only, 1, &cc, a->ctx);
        } else {
            r = ma_context_init(NULL, 0, &cc, a->ctx);
        }
        if (r != MA_SUCCESS) {
            set_err(err, errlen, "no audio backend", r);
            free(a->ctx);
            free(a->dev);
            a->ctx = NULL;
            a->dev = NULL;
            return -2;
        }
        int period = buffer_ms / 3;
        if (period < 5) period = 5;
        if (period > 100) period = 100;
        ma_device_config dc = ma_device_config_init(ma_device_type_playback);
        dc.playback.format = ma_format_s16;
        dc.playback.channels = (ma_uint32)a->channels;
        dc.sampleRate = (ma_uint32)a->rate;
        dc.periodSizeInMilliseconds = (ma_uint32)period;
        dc.periods = 3;
        dc.performanceProfile = ma_performance_profile_low_latency;
        dc.dataCallback = data_callback;
        dc.pUserData = a;
        r = ma_device_init(a->ctx, &dc, a->dev);
        if (r != MA_SUCCESS) {
            set_err(err, errlen, "cannot open the audio device", r);
            ma_context_uninit(a->ctx);
            free(a->ctx);
            free(a->dev);
            a->ctx = NULL;
            a->dev = NULL;
            return -3;
        }
    }
    atomic_store(&a->underruns, 0);
    atomic_store(&a->running, 1);
    ma_result r = ma_device_start(a->dev);
    if (r != MA_SUCCESS) {
        atomic_store(&a->running, 0);
        set_err(err, errlen, "cannot start the audio device", r);
        close_device(a);
        return -4;
    }
    return 0;
}

void pz_audio_pause(pz_audio *a) {
    if (!a || !a->dev || !atomic_load(&a->running)) return;
    ma_device_stop(a->dev); /* returns when the callback is no longer running */
    atomic_store(&a->running, 0);
}

void pz_audio_stop(pz_audio *a) {
    if (!a) return;
    atomic_store(&a->running, 0);
    close_device(a);
}

int pz_audio_free(const pz_audio *a) {
    if (!a) return 0;
    uint32_t used = atomic_load_explicit(&a->wr, memory_order_relaxed) - atomic_load_explicit(&a->rd, memory_order_acquire);
    return (int)(a->mask + 1 - used);
}

int pz_audio_buffered(const pz_audio *a) {
    if (!a) return 0;
    return (int)(atomic_load_explicit(&a->wr, memory_order_relaxed) - atomic_load_explicit(&a->rd, memory_order_acquire));
}

int pz_audio_write(pz_audio *a, const short *samples, int count) {
    if (!a || !samples || count <= 0) return 0;
    uint32_t w = atomic_load_explicit(&a->wr, memory_order_relaxed);
    uint32_t r = atomic_load_explicit(&a->rd, memory_order_acquire);
    uint32_t room = a->mask + 1 - (w - r);
    uint32_t n = (uint32_t)count;
    if (n > room) n = room;
    n -= n % (uint32_t)a->channels;
    for (uint32_t i = 0; i < n; i++) a->buf[(w + i) & a->mask] = samples[i];
    atomic_store_explicit(&a->wr, w + n, memory_order_release);
    return (int)n;
}

void pz_audio_clear(pz_audio *a) {
    if (!a) return;
    if (atomic_load(&a->running)) {
        /* The callback owns rd while it runs: ask it to catch up. */
        atomic_fetch_add_explicit(&a->clear_req, 1, memory_order_release);
        return;
    }
    atomic_store_explicit(&a->rd, atomic_load_explicit(&a->wr, memory_order_acquire), memory_order_release);
    a->clear_seen = atomic_load_explicit(&a->clear_req, memory_order_acquire);
}

unsigned pz_audio_underruns(const pz_audio *a) {
    return a ? atomic_load_explicit(&a->underruns, memory_order_relaxed) : 0;
}

int pz_audio_running(const pz_audio *a) { return a ? atomic_load(&a->running) : 0; }
