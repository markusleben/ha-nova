package main

// reasonsShown: the most reasons a plan or apply prints by default. A check
// over a whole home (a Zigbee join reads every automation) found about 600
// at a real home, each with its via path, and printed every one into a chat
// agent's context (2026-12-03). The stored plan keeps them all, and
// --all-reasons prints them.
const reasonsShown = 8

// shortReasons: the reasons as printed, and every reason counted per code
// when the list is cut. Up to reasonsShown pass as they are. A longer list
// keeps only the reasons that set the tier (decisive; all of them when that
// is unknown), each code's first one ahead of a second of any code.
func shortReasons(reasons []tierReason, decisive map[string]bool) ([]tierReason, map[string]int) {
	if len(reasons) <= reasonsShown {
		return reasons, nil
	}
	counts, listed := map[string]int{}, map[string]bool{}
	var first, rest []tierReason
	for _, r := range reasons {
		counts[r.Code]++
		switch {
		case len(decisive) > 0 && !decisive[r.key()]:
		case !listed[r.Code]:
			listed[r.Code] = true
			first = append(first, r)
		default:
			rest = append(rest, r)
		}
	}
	shown := append(first, rest...)
	return shown[:min(len(shown), reasonsShown)], counts
}
