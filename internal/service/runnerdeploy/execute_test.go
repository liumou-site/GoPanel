package runnerdeploy

import (
	"reflect"
	"testing"
)

func TestSplitImageList(t *testing.T) {
	got := splitImageList("registry.example.com/app/api:latest, registry.example.com/app/web:v2\nregistry.example.com/app/api:latest;")
	want := []string{"registry.example.com/app/api:latest", "registry.example.com/app/web:v2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitImageList = %v, want %v", got, want)
	}
}

func TestParseComposeImages(t *testing.T) {
	content := "services:\n  api:\n    image: registry.example.com/app/api:latest\n  web:\n    image: \"registry.example.com/app/web:v1\"\n  dyn:\n    image: ${IMAGE:-fallback}\n"
	got := parseComposeImages(content)
	want := []string{"registry.example.com/app/api:latest", "registry.example.com/app/web:v1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseComposeImages = %v, want %v", got, want)
	}
}
