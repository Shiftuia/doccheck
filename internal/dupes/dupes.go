// Package dupes finds near-duplicate requirements (R25): it normalises a
// requirement's text into words, shingles them into word 3-grams, and scores
// every pair of requirements that share at least one shingle by the Jaccard
// index of their shingle sets. Only pairs sharing a shingle are ever scored:
// a shingle shared by k requirements adds about k²/2 pair increments, so
// boilerplate text shared by many requirements costs quadratically in those
// requirements.
package dupes

import (
	"hash/fnv"
	"sort"
	"strings"
	"unicode"
)

// stopWords are dropped before shingling: docs/config.md "Near-duplicates".
var stopWords = wordSet("a an and are as at be by for from given if in is it its may must of on or " +
	"shall should that the then this to when with requirement scenario")

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// Words normalises text into the words docs/config.md's algorithm compares:
// lowercased, split on every rune that is not a letter or digit, stop words
// dropped.
func Words(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var out []string
	for _, w := range fields {
		if !stopWords[w] {
			out = append(out, w)
		}
	}
	return out
}

// shingles returns the set of word 3-grams of words, each hashed once
// (FNV-64), sorted.
func shingles(words []string) []uint64 {
	if len(words) < 3 {
		return nil
	}
	set := make(map[uint64]bool, len(words))
	for i := 0; i+2 < len(words); i++ {
		h := fnv.New64()
		h.Write([]byte(words[i]))
		h.Write([]byte{0})
		h.Write([]byte(words[i+1]))
		h.Write([]byte{0})
		h.Write([]byte(words[i+2]))
		set[h.Sum64()] = true
	}
	out := make([]uint64, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Requirement is one block to compare: its normalised words.
type Requirement struct {
	Words []string
}

// Pair is a found near-duplicate: the indices of the two requirements in the
// slice given to Find, and their Jaccard score.
type Pair struct {
	A, B  int
	Score float64
}

// Find returns every pair of reqs (by index) whose shingle Jaccard score is
// at least threshold. A requirement with fewer than minWords words, or with
// no shingle, is never compared. Each pair is reported once.
func Find(reqs []Requirement, minWords int, threshold float64) []Pair {
	type candidate struct {
		idx      int
		shingles []uint64
	}
	var cands []candidate
	for i, r := range reqs {
		if len(r.Words) < minWords {
			continue
		}
		sh := shingles(r.Words)
		if len(sh) == 0 {
			continue
		}
		cands = append(cands, candidate{idx: i, shingles: sh})
	}

	// Inverted index: shingle hash -> positions (into cands) of every
	// requirement carrying it. Only requirements sharing a shingle are ever
	// paired, so the cost tracks the shingles actually shared.
	index := map[uint64][]int{}
	for pos, c := range cands {
		for _, h := range c.shingles {
			index[h] = append(index[h], pos)
		}
	}

	shared := map[int64]int{}
	for _, positions := range index {
		for a := 0; a < len(positions); a++ {
			for b := a + 1; b < len(positions); b++ {
				p, q := positions[a], positions[b]
				if p > q {
					p, q = q, p
				}
				shared[int64(p)<<32|int64(q)]++
			}
		}
	}

	var out []Pair
	for key, sh := range shared {
		p, q := int(key>>32), int(key&0xffffffff)
		cp, cq := cands[p], cands[q]
		union := len(cp.shingles) + len(cq.shingles) - sh
		score := float64(sh) / float64(union)
		if score >= threshold {
			out = append(out, Pair{A: cp.idx, B: cq.idx, Score: score})
		}
	}
	return out
}
