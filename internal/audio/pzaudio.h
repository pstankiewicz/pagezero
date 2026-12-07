/*
 * pzaudio.h: audio output for PageZero, a thin C layer over miniaudio.
 *
 * A pz_audio is a ring buffer of 16-bit samples plus an output device that
 * pulls from it. The device callback runs on miniaudio's own thread and only
 * reads the ring: it never calls back into Go and takes no lock, so a pause
 * of the Go garbage collector cannot stall it. The writer (one thread) fills
 * the ring; when the ring runs dry the callback plays silence and counts an
 * underrun.
 *
 * Creating a pz_audio touches no hardware and starts no thread. The device
 * is opened by pz_audio_start and closed by pz_audio_stop: while stopped
 * nothing runs on the audio side at all. pz_audio_pause stops the callback
 * but keeps the device open for a quick resume.
 */
#ifndef PZAUDIO_H
#define PZAUDIO_H

#ifdef __cplusplus
extern "C" {
#endif

typedef struct pz_audio pz_audio;

enum pz_backend {
    PZ_BACKEND_AUTO = 0, /* the system's: Core Audio, WASAPI, PulseAudio or ALSA */
    PZ_BACKEND_NULL = 1  /* miniaudio's null device: a real callback thread, no hardware */
};

/* The version of the vendored miniaudio, e.g. "0.11.26". */
const char *pz_audio_version(void);

/* Makes the ring: channels 1..2, rate in Hz, ring_frames a power of two. Returns
 * NULL on bad arguments or out of memory. */
pz_audio *pz_audio_new(int channels, int rate, int ring_frames);

/* Stops the device if it is open and frees everything. */
void pz_audio_delete(pz_audio *a);

/* Opens the device if needed (backend and the device buffer of
 * buffer_ms, split into 3 periods, are used on the opening) and starts the
 * callback. Returns 0 on success; otherwise a negative number and a message
 * in err. */
int pz_audio_start(pz_audio *a, int backend, int buffer_ms, char *err, int errlen);

/* Stops the callback; the device stays open. */
void pz_audio_pause(pz_audio *a);

/* Stops the callback and closes the device: no audio thread is left. */
void pz_audio_stop(pz_audio *a);

/* Writer side (one thread). Counts are in samples (frames times channels).
 * Writes copy at most the free room; the return value is the number accepted
 * (a multiple of channels). */
int pz_audio_write(pz_audio *a, const short *samples, int count);
int pz_audio_free(const pz_audio *a);
int pz_audio_buffered(const pz_audio *a);

/* Drops the buffered samples. */
void pz_audio_clear(pz_audio *a);

/* The number of callback runs that found the ring short of samples since
 * the last pz_audio_start. */
unsigned pz_audio_underruns(const pz_audio *a);

/* 1 while the callback runs. */
int pz_audio_running(const pz_audio *a);

/* Reads up to count samples from the ring into out (the work the callback
 * does), for tests that have no device. Returns the number copied; the rest
 * of out is zeroed. */
int pz_audio_read_for_test(pz_audio *a, short *out, int count);

#ifdef __cplusplus
}
#endif

#endif
