package kernel

import (
	"fmt"
	"math"
)

// HomeostasisPID applies Norbert Wiener's Control Theory + Ecological Carrying Capacity +
// Medical Physiological Homeostasis to regulate XYZ's decentralized commons automatically:
//   - Under calm human load (load <= targetCapacity): smoothly relaxes anti-spam stamp bits
//     to MinBits (near-zero friction for real humans!).
//   - Under sudden spam/DDoS flood (load > targetCapacity): PID controller automatically
//     escalates anti-spam stamp difficulty up to MaxBits to protect volunteers & hardware,
//     then gracefully recovers back to calm baseline once the flood subsides.
type HomeostasisPID struct {
	TargetLoad float64 // healthy carrying capacity (requests/sec)
	Kp, Ki, Kd float64
	MinBits    int
	MaxBits    int

	integral float64
	prevErr  float64
	curBits  int
}

func NewHomeostasisPID(targetLoad float64, minBits, maxBits int) *HomeostasisPID {
	if minBits < 4 {
		minBits = 4
	}
	if maxBits < minBits {
		maxBits = minBits + 8
	}
	return &HomeostasisPID{
		TargetLoad: targetLoad,
		Kp:         0.08,
		Ki:         0.015,
		Kd:         0.02,
		MinBits:    minBits,
		MaxBits:    maxBits,
		curBits:    minBits,
	}
}

// ObserveLoad feeds live observed ingress load into the PID homeostasis loop and returns
// the updated adaptive Hashcash difficulty bits + health state ("calm", "elevated", "shielded").
func (p *HomeostasisPID) ObserveLoad(observedLoad float64) (bits int, state string) {
	err := observedLoad - p.TargetLoad
	// Anti-windup clamping on integral term
	p.integral = math.Max(-200, math.Min(400, p.integral+err))
	deriv := err - p.prevErr
	p.prevErr = err

	control := p.Kp*err + p.Ki*p.integral + p.Kd*deriv
	rawBits := float64(p.MinBits) + control
	if rawBits < float64(p.MinBits) {
		rawBits = float64(p.MinBits)
	}
	if rawBits > float64(p.MaxBits) {
		rawBits = float64(p.MaxBits)
	}
	p.curBits = int(math.Round(rawBits))

	switch {
	case p.curBits <= p.MinBits+1:
		state = "calm"
	case p.curBits < p.MaxBits-1:
		state = "elevated"
	default:
		state = "shielded"
	}
	return p.curBits, state
}

func (p *HomeostasisPID) CurrentBits() int {
	return p.curBits
}

// PostWishGuarded wires Control-Theory Homeostasis + Zero-Money Anti-Sybil directly into
// the live DistributedWishSea write gate (closing the open gap from our self-audit!).
func (d *DistributedWishSea) PostWishGuarded(wisherID, tag, desc string, public bool, stamp HashcashStamp, pid *HomeostasisPID) (CommonsWish, error) {
	minBits := 8
	if pid != nil {
		minBits = pid.CurrentBits()
	}
	if public {
		if stamp.Payload != wisherID+"|"+tag+"|"+desc || !VerifyZeroMoneyStamp(stamp, minBits) {
			return CommonsWish{}, fmt.Errorf("ERR_ANTI_SYBIL_STAMP_REQUIRED:min_bits=%d", minBits)
		}
	}
	return d.PostWishDurable(wisherID, tag, desc, public)
}
