package gcprobe

import "github.com/rymiyamoto/plate-forge/packages/core/domain/outline"

func CountBroken(rounds int32, grow func(pairs int) outline.Ring) int32 { return count(rounds, grow) }

func GrowRing(pairs int) outline.Ring { return grow(pairs) }

func IsIntact(ring outline.Ring) bool { return intact(ring) }
