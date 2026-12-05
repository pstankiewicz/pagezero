/*
 * PAGEZERO PATCH: this file is not part of libresidfp 1.3.0.
 *
 * VoiceTap lets a caller read the output of each of the three voices, before
 * the filter and the volume, at the rate of the audio samples. The filter adds
 * the voice values it computes anyway to the sums here (nothing is computed
 * for the tap when it is not set), and the SID emits their mean to the output
 * buffer whenever it makes an audio sample. Licence: GPL-2.0-or-later, like
 * the rest of the library.
 */

#ifndef VOICETAP_H
#define VOICETAP_H

#include <cstdint>

namespace reSIDfp
{

struct VoiceTap
{
    /// Sums of the voice values since the last audio sample, and their count.
    int64_t sum[3] = {0, 0, 0};
    int32_t count = 0;

    /// Output: three values (voice 1, 2, 3) per audio sample, room for cap samples.
    int16_t* out = nullptr;
    int cap = 0;
    int len = 0;

    /// Called by the SID when it makes an audio sample.
    void emit()
    {
        if (len < cap && out != nullptr)
        {
            for (int i = 0; i < 3; i++)
            {
                int64_t v = count > 0 ? sum[i] / count : 0;
                if (v > 32767) v = 32767;
                if (v < -32768) v = -32768;
                out[3 * len + i] = static_cast<int16_t>(v);
            }
            len++;
        }
        sum[0] = sum[1] = sum[2] = 0;
        count = 0;
    }
};

} // namespace reSIDfp

#endif
