package object

import (
	"fmt"
	"strings"

	zstdlib "github.com/theawakener0/Zod/stdlib"
)

// TopicDoc is the structured form of a Zodox entry, used by editor tooling
// (hover, completion, signature help) while HelpText renders the same data as
// plain text for the CLI and REPL.
type TopicDoc struct {
	Signature string
	Summary   string
	Detail    string
	Example   string
	SeeAlso   string
}

// DocFor returns the structured documentation entry for topic, if one exists.
func DocFor(topic string) (TopicDoc, bool) {
	lower := strings.ToLower(strings.TrimSpace(topic))
	if lower == "" {
		return TopicDoc{}, false
	}
	if key, ok := typeTopics[lower]; ok {
		lower = key
	}
	entry, ok := docTopics[lower]
	if !ok {
		return TopicDoc{}, false
	}
	return TopicDoc{
		Signature: entry.Signature,
		Summary:   entry.Summary,
		Detail:    entry.Detail,
		Example:   entry.Example,
		SeeAlso:   entry.SeeAlso,
	}, true
}

// ModuleDoc returns structured documentation for a shipped standard library
// module. The name may be given as "fmt", "std/fmt", or "std/fmt.zd".
func ModuleDoc(name string) (TopicDoc, bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	lower = strings.TrimPrefix(lower, "std/")
	lower = strings.TrimSuffix(lower, ".zd")
	desc, ok := moduleDescriptions[lower]
	if !ok {
		return TopicDoc{}, false
	}
	found := false
	for _, m := range zstdlib.ModuleNames() {
		if m == lower {
			found = true
			break
		}
	}
	if !found {
		return TopicDoc{}, false
	}
	return TopicDoc{
		Signature: fmt.Sprintf("import \"std/%s\" as %s", lower, lower),
		Summary:   desc,
		Detail:    "Standard library module. Members are the module's public (pub) bindings.",
	}, true
}
