package service

// Warning is a side effect of a change that succeeded but that the user
// should know about, such as rates that mean something different after a
// Currency change. Operations return warnings alongside their result, and
// each adapter decides how to show them.
type Warning struct {
	Message string
}
