/*
 * pzsid.h: the thin C interface over reSIDfp that PageZero uses.
 *
 * One pz_sid is one SID chip. Nothing here is thread-safe: the caller (the Go
 * wrapper) uses a chip from one goroutine at a time. No C++ exception crosses
 * this interface; failures come back as 0 or a negative number.
 *
 * Cycles are CPU (phi2) cycles of the clock given to pz_sid_set_sampling.
 */
#ifndef PZSID_H
#define PZSID_H

#ifdef __cplusplus
extern "C" {
#endif

typedef struct pz_sid pz_sid;

enum pz_model {
    PZ_SID_6581 = 0,
    PZ_SID_8580 = 1
};

enum pz_resample {
    PZ_RESAMPLE_DECIMATE = 0, /* linear interpolation: fast, low quality */
    PZ_RESAMPLE_SINC = 1,     /* sinc resampling: high quality */
    PZ_RESAMPLE_NONE = 2      /* no resampling: one sample per cycle */
};

/* Version string of the vendored reSIDfp, e.g. "1.3.0". */
const char *pz_sid_version(void);

/* Creates a chip, reset, with the 6581 or 8580 model; NULL on failure.
 * Sampling must be set before the first pz_sid_clock. */
pz_sid *pz_sid_create(int model);
void pz_sid_destroy(pz_sid *s);

/* Returns 1 on success, 0 when the model is unknown. Keeps the register
 * state. */
int pz_sid_set_model(pz_sid *s, int model);
int pz_sid_model(const pz_sid *s);

/* Sets the clock (985248 PAL, 1022727 NTSC), the resampling method and the
 * output rate in Hz. Returns 1 on success, 0 when reSIDfp refuses the
 * combination (rate too low for the clock, unknown method). */
int pz_sid_set_sampling(pz_sid *s, double clock_hz, int method, double rate_hz);

/* Reset to the power-on state; the mute mask is kept. */
void pz_sid_reset(pz_sid *s);

/* Writes register 0..31 (higher bits of reg are ignored). Writes to the
 * control register of a muted voice have the gate and waveform bits cleared. */
void pz_sid_write(pz_sid *s, unsigned reg, unsigned value);

/* Reads like the chip: write-only registers return the bus value. */
unsigned pz_sid_read(pz_sid *s, unsigned reg);

/* Reads without side effects. $1B is the oscillator of voice 3 (OSC3) and
 * $1C its envelope (ENV3). */
unsigned pz_sid_peek(const pz_sid *s, unsigned reg);

/* Mutes or unmutes voice 0..2 at once. A muted voice is silent whatever the
 * tune writes; unmuting restores the last control value written. */
void pz_sid_set_voice_mute(pz_sid *s, int voice, int mute);
int pz_sid_voice_muted(const pz_sid *s, int voice);

/* Turns the analog filter emulation on (the default) or off. */
void pz_sid_enable_filter(pz_sid *s, int on);

/* Runs the chip for the given number of cycles and writes the samples it
 * produced to buf (at most cap). Returns the number of samples, or -1 when
 * cap may be too small for the cycles (nothing is run then) or the chip is
 * not set up. pz_sid_max_samples gives the bound used for the check. */
int pz_sid_clock(pz_sid *s, unsigned cycles, short *buf, int cap);
int pz_sid_max_samples(const pz_sid *s, unsigned cycles);

/* Runs only the digital part of the chip (the oscillators and the envelope
 * generators) for the given number of cycles: no filter, no output, no
 * sampling needed. The analog part keeps its state. */
void pz_sid_clock_digital(pz_sid *s, unsigned cycles);

/* The voice scope: while it is on, pz_sid_clock also records the output of the
 * three voices (before the filter and the volume) for every audio sample, as
 * the mean over the cycles of that sample. It needs the PageZero patch of
 * reSIDfp (third_party/README.md). pz_sid_scope_enable returns 1 on success.
 * pz_sid_scope_take copies the recorded samples, three int16 values (voice 1,
 * 2, 3) per sample, to dst (room for cap samples), drops them from the chip and
 * returns how many it copied; the rest stay for the next call. */
int pz_sid_scope_enable(pz_sid *s, int on);
int pz_sid_scope_take(pz_sid *s, short *dst, int cap);

#ifdef __cplusplus
}
#endif

#endif
