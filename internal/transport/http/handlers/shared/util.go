package shared

import (
	"fmt"
	"strings"
)

func NormalizeAnyID(value any) string {
	if value == nil {
		return ""
	}

	return strings.TrimSpace(fmt.Sprintf("%v", value))
}

func NormalizeComparableText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		// The same text as the general case, without formatting.
		return strings.ToLower(strings.TrimSpace(typed))
	}

	return strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", value)))
}
