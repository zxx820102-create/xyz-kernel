package kernel

import "github.com/zxx820102-create/xyz-kernel/kernel/trispiral"

// Re-export standalone kernel/trispiral subpackage types for backward compatibility.
type (
	SpiralTier      = trispiral.SpiralTier
	WisdomCapsule   = trispiral.WisdomCapsule
	FailedLesson    = trispiral.FailedLesson
	TriSpiralRouter = trispiral.Router
)

const (
	TierSmallXYZ  = trispiral.TierSmallXYZ
	TierMediumXYZ = trispiral.TierMediumXYZ
	TierLargeXYZ  = trispiral.TierLargeXYZ
)

// NewTriSpiralRouter creates an empty three-tier evolution router.
func NewTriSpiralRouter() *TriSpiralRouter { return trispiral.NewRouter() }
