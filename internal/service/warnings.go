package service

// Warning is a side effect of a change that succeeded but that the user
// should know about, such as rates that mean something different after a
// Currency change. Operations return warnings alongside their result, and
// each adapter decides how to show them. CheckUpdateClient,
// CheckUpdateProject, CheckCreateEntry and CheckUpdateEntry return them
// before a change is made, so it can be confirmed first.
type Warning struct {
	Message string
	// Overlaps is the other Entry an overlap warning is about, so an
	// adapter can name it in the user's formats; nil for other warnings.
	Overlaps *Entry
}

// Text is the warning to show, with any Entry it names dated in
// dateLayout and its times in minuteLayout, or secondLayout when either
// time has seconds.
func (w Warning) Text(dateLayout, minuteLayout, secondLayout string) string {
	if w.Overlaps == nil {
		return w.Message
	}
	return "Overlaps " + w.Overlaps.label(dateLayout, minuteLayout, secondLayout)
}
