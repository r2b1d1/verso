package seen

// Windows has no owner-only mode bits to set; the folder of the user's own profile is already private.
func isUnsupported(error) bool { return true }
