package model

import (
	"reflect"
	"testing"
)

func TestModelChannelAliases(t *testing.T) {
	channel := ModelChannel{Models: []string{"upstream", "plain"}, ModelAliases: map[string]string{"upstream": "platform"}}
	if got := channel.PlatformModels(); !reflect.DeepEqual(got, []string{"platform", "plain"}) {
		t.Fatalf("PlatformModels() = %v", got)
	}
	for input, want := range map[string]string{"platform": "upstream", "plain": "plain", "upstream": "upstream", "missing": "missing"} {
		if got := channel.UpstreamModel(input); got != want {
			t.Errorf("UpstreamModel(%q) = %q, want %q", input, got, want)
		}
	}
	// An aliased original name must not shadow another model's platform name.
	channel = ModelChannel{Models: []string{"first", "second"}, ModelAliases: map[string]string{"first": "second", "second": "third"}}
	if got := channel.UpstreamModel("second"); got != "first" {
		t.Fatalf("UpstreamModel(second) = %q, want first", got)
	}
	if !reflect.DeepEqual(channel.Models, []string{"first", "second"}) {
		t.Fatal("upstream models were modified")
	}
}
