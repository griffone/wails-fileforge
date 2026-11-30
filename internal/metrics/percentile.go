package metrics

import "math"

// Percentile estimates the p-th percentile (0 <= p <= 1) of a duration
// histogram in milliseconds. It returns the upper bound of the bucket that
// contains the target rank, so the result is a coarse upper-bound estimate,
// never an exact measurement: bucket 0 (<1ms) reports 1ms, bucket k reports
// 2^k ms, and the last bucket is clamped at 2^23ms. A non-positive total or an
// empty histogram reports 0.
func Percentile(buckets [24]int, total int, p float64) float64 {
	if total <= 0 {
		return 0
	}

	clamped := math.Max(0, math.Min(1, p))
	rank := int(math.Ceil(clamped * float64(total)))
	if rank < 1 {
		rank = 1
	}

	seen := 0
	for index, count := range buckets {
		seen += count
		if seen < rank {
			continue
		}
		if index == 0 {
			return 1
		}
		return float64(int64(1) << index)
	}

	// The caller's total exceeded the histogram counts; report the top bound.
	return float64(int64(1) << 23)
}
