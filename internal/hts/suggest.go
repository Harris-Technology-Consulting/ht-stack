package hts

import "strings"

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	prev := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur := make([]int, len(br)+1)
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(br)]
}

// closest returns the candidate nearest to input, or "" when nothing is close enough to guess.
// A candidate counts as close when input is a prefix of it, or is within a couple of edits.
func closest(input string, candidates []string) string {
	input = strings.ToLower(strings.TrimLeft(input, "-"))
	if input == "" {
		return ""
	}
	limit := 1
	if len(input) >= 3 {
		limit = 2
	}
	best, bestScore := "", limit+1
	for _, c := range candidates {
		name := strings.ToLower(strings.TrimLeft(c, "-"))
		score := editDistance(input, name)
		if len(input) >= 2 && strings.HasPrefix(name, input) {
			score = 0
		}
		if score < bestScore {
			best, bestScore = c, score
		}
	}
	return best
}
