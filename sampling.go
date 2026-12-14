package log

import "sync/atomic"

// sampler decides which records below ERROR are written.
type sampler struct {
	first, thereafter uint64
	counter           atomic.Uint64
}

func newSampler(config *SamplingConfig) *sampler {
	return &sampler{
		first:      uint64(max(config.First, 0)),
		thereafter: uint64(max(config.Thereafter, 0)),
	}
}

// allow counts one record and reports whether it is written.
func (s *sampler) allow() bool {
	count := s.counter.Add(1)
	if count <= s.first {
		return true
	}
	return s.thereafter > 0 && (count-s.first)%s.thereafter == 0
}
