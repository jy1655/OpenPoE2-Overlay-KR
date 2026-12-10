//go:build !windows

package app

import "context"

func koreanDictation(context.Context, context.Context, func()) VoiceResult {
	return VoiceResult{Status: "unavailable"}
}
