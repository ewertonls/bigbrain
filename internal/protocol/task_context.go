package protocol

import (
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/mod/semver"
)

// TaskContext contains only observations supplied by the caller. An absent
// key has no value, including for boolean facts.
type TaskContext map[string]any

var taskFields = []string{
	"build.linkage", "deployment.mode", "language", "library.name", "library.version",
	"native_library.available", "runtime.version", "target.arch", "target.os",
}

// MissingFields returns the v1 facts for which the task has no observation.
func (c TaskContext) MissingFields() []string {
	missing := []string{}
	for _, key := range taskFields {
		if _, observed := c[key]; !observed {
			missing = append(missing, key)
		}
	}
	return missing
}

func (c TaskContext) Validate() error {
	if c == nil || len(c) > 32 {
		return NewError("INVALID_REQUEST", "Task context must be an object with at most 32 facts.")
	}
	for key, value := range c {
		if !validFact(key, value) {
			return NewError("INVALID_REQUEST", "Unknown context key or invalid fact type or size.")
		}
	}
	return nil
}

func validFact(field string, value any) bool {
	if field == "native_library.available" {
		_, ok := value.(bool)
		return ok
	}
	s, ok := value.(string)
	return ok && slices.Contains(taskFields, field) && len(s) <= 256 && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func versionField(field string) bool { return field == "library.version" || field == "runtime.version" }

// x/mod/semver expects a leading v and accepts shorthand forms. The wire
// spelling is SemVer 2.0.0 with all three numeric components and no prefix.
func validSemver(value string) bool {
	core, _, _ := strings.Cut(value, "+")
	core, _, _ = strings.Cut(core, "-")
	return strings.Count(core, ".") == 2 && semver.IsValid("v"+value)
}

func compareSemver(a, b string) int { return semver.Compare("v"+a, "v"+b) }
