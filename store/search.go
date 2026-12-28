package store

import "regexp"

// Matches reports whether re matches the verse's text folded with package
// fold: lowercased and without diacritics. re should be compiled from a
// pattern folded with fold.Pattern, so that it matches regardless of case and
// diacritics.
func (v *Verse) Matches(re *regexp.Regexp) bool {
	return re.MatchString(v.folded)
}
