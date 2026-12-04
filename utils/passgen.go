package utils

import (
	"crypto/rand"
	"math"
	"math/big"
	"strings"
)

const (
	lowerChars   = "abcdefghijklmnopqrstuvwxyz"
	upperChars   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digitChars   = "0123456789"
	symbolChars  = "!@#$%^&*()-_=+[]{};:,.?"
	ambiguousSet = "Il1O0o"
)

// GenOptions configures password generation.
type GenOptions struct {
	Length      int
	Numbers     bool
	Symbols     bool
	NoAmbiguous bool // drop look-alike characters such as l, 1, O and 0
}

func strip(set string, drop bool) string {
	if !drop {
		return set
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(ambiguousSet, r) {
			return -1
		}
		return r
	}, set)
}

func (o GenOptions) classes() []string {
	cl := []string{strip(lowerChars, o.NoAmbiguous), strip(upperChars, o.NoAmbiguous)}
	if o.Numbers {
		cl = append(cl, strip(digitChars, o.NoAmbiguous))
	}
	if o.Symbols {
		cl = append(cl, symbolChars)
	}
	return cl
}

// Charset returns every character that may appear in a generated password.
func (o GenOptions) Charset() string { return strings.Join(o.classes(), "") }

// Entropy returns the password entropy in bits.
func (o GenOptions) Entropy() float64 {
	n := len(o.Charset())
	if n == 0 || o.Length <= 0 {
		return 0
	}
	return float64(o.Length) * math.Log2(float64(n))
}

func randIndex(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err) // crypto/rand never fails on Linux
	}
	return int(v.Int64())
}

// RandomChar returns a random character from the charset (used for animations).
func RandomChar(charset string) byte { return charset[randIndex(len(charset))] }

// GeneratePassword creates a cryptographically secure password that contains
// at least one character of every enabled class.
func GeneratePassword(o GenOptions) string {
	classes := o.classes()
	if o.Length < len(classes) {
		o.Length = len(classes)
	}
	all := strings.Join(classes, "")
	out := make([]byte, o.Length)
	for i := range out {
		out[i] = all[randIndex(len(all))]
	}
	// guarantee one of each class at distinct random positions
	positions := make([]int, o.Length)
	for i := range positions {
		positions[i] = i
	}
	for i := len(positions) - 1; i > 0; i-- {
		j := randIndex(i + 1)
		positions[i], positions[j] = positions[j], positions[i]
	}
	for i, cl := range classes {
		out[positions[i]] = cl[randIndex(len(cl))]
	}
	return string(out)
}

// Strength rates entropy into a 0..1 score and a label.
func Strength(bits float64) (float64, string) {
	score := math.Min(bits/128, 1)
	switch {
	case bits < 40:
		return score, "weak"
	case bits < 60:
		return score, "fair"
	case bits < 80:
		return score, "good"
	case bits < 110:
		return score, "strong"
	default:
		return score, "excellent"
	}
}

// EstimateEntropy estimates entropy of an arbitrary user supplied password.
func EstimateEntropy(pw string) float64 {
	if pw == "" {
		return 0
	}
	pool := 0
	if strings.ContainsAny(pw, lowerChars) {
		pool += 26
	}
	if strings.ContainsAny(pw, upperChars) {
		pool += 26
	}
	if strings.ContainsAny(pw, digitChars) {
		pool += 10
	}
	if strings.IndexFunc(pw, func(r rune) bool {
		return !strings.ContainsRune(lowerChars+upperChars+digitChars, r)
	}) >= 0 {
		pool += 32
	}
	return float64(len([]rune(pw))) * math.Log2(float64(pool))
}
