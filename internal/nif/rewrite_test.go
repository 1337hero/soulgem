package nif

import (
	"bytes"
	"strings"
	"testing"
)

func TestRewriteChangesOnlyWhatItIsAsked(t *testing.T) {
	data, _ := skinnedFixture()
	file, err := Parse(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	same, err := file.Rewrite(Edit{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(same, data) {
		t.Fatal("an empty edit changed the file")
	}

	out, err := file.Rewrite(Edit{
		Name:    func(s string) string { return strings.Replace(s, "Body", "VeraBody", 1) },
		Texture: func(s string) string { return strings.Replace(s, `actors\`, `actors\vera\`, 1) },
	})
	if err != nil {
		t.Fatal(err)
	}
	edited, err := Parse(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	was, now := file.Shapes[0], edited.Shapes[0]
	if now.Name != "VeraBody" || now.Textures[0] != `textures\actors\vera\skin.dds` {
		t.Fatalf("got shape %q textures %q", now.Name, now.Textures)
	}
	if len(now.Positions) != len(was.Positions) || now.Positions[1] != was.Positions[1] || now.Glossiness != was.Glossiness {
		t.Fatal("blocks after the resized texture set did not survive")
	}
}
