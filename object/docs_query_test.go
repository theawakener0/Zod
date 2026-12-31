package object

import (
	"strings"
	"testing"
)

func TestDocForStructuredTopics(t *testing.T) {
	td, ok := DocFor("len")
	if !ok {
		t.Fatal("DocFor(len) not found")
	}
	if !strings.Contains(td.Signature, "len(") || td.Summary == "" {
		t.Fatalf("incomplete len docs: %+v", td)
	}
	// Case-insensitive lookup, including type topics.
	if got, ok := DocFor("INTEGER"); !ok || got.Signature == "" {
		t.Fatalf("DocFor(INTEGER) = %+v, %v", got, ok)
	}
	if _, ok := DocFor("no_such_topic_xyz"); ok {
		t.Fatal("DocFor found unknown topic")
	}
}

func TestModuleDocStructuredTopics(t *testing.T) {
	td, ok := ModuleDoc("std/fmt")
	if !ok {
		t.Fatal("ModuleDoc(std/fmt) not found")
	}
	if !strings.Contains(td.Signature, "import \"std/fmt\"") || td.Summary == "" {
		t.Fatalf("incomplete fmt module docs: %+v", td)
	}
	if _, ok := ModuleDoc("fmt.zd"); !ok {
		t.Fatal("ModuleDoc(fmt.zd) not found")
	}
	if _, ok := ModuleDoc("std/no_such_module_xyz"); ok {
		t.Fatal("ModuleDoc found unknown module")
	}
}
